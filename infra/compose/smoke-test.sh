#!/usr/bin/env bash
# End-to-end smoke test of the development stack. Run after
#   docker compose -f compose.dev.yml up -d --wait
# Needs curl and jq. Exits non-zero on the first failure.
set -euo pipefail

COMPOSE=(docker compose -f "${COMPOSE_FILE_PATH:-compose.dev.yml}")
BASE=${LOOP_BASE_URL:-http://localhost:8080}
pass() { printf 'ok   %s\n' "$1"; }
fail() { printf 'FAIL %s\n' "$1" >&2; exit 1; }
status() { curl -s -o /dev/null -w '%{http_code}' "$@"; }
secret() { "${COMPOSE[@]}" exec -T vault-agent cat "/secrets/$1"; }

# 1. Sign in as the development creator (password from Vault).
TOKEN_URL="$BASE/auth/realms/loop/protocol/openid-connect/token"
signin=$(curl -sf "$TOKEN_URL" -d grant_type=password -d client_id=loop-dev-cli -d username=creator \
  --data-urlencode "password=$(secret keycloak-init/creator-password)")
token=$(jq -r .access_token <<<"$signin")
[ -n "$token" ] && [ "$token" != null ] || fail "sign in through Keycloak"
pass "sign in through Keycloak (gateway /auth)"

# 1b. Token policy: 10-minute access tokens, refresh tokens rotate and
# cannot be used twice.
ttl=$(jq -r .expires_in <<<"$signin")
[ "$ttl" -ge 590 ] && [ "$ttl" -le 600 ] || fail "access token lifetime is ${ttl}s, want 600s"
rt1=$(jq -r .refresh_token <<<"$signin")
rt2=$(curl -sf "$TOKEN_URL" -d grant_type=refresh_token -d client_id=loop-dev-cli -d "refresh_token=$rt1" | jq -r .refresh_token)
[ -n "$rt2" ] && [ "$rt2" != null ] && [ "$rt2" != "$rt1" ] || fail "refresh did not return a new refresh token"
[ "$(status "$TOKEN_URL" -d grant_type=refresh_token -d client_id=loop-dev-cli -d "refresh_token=$rt1")" = 400 ] || fail "a used refresh token was accepted again"
pass "access tokens last 10 minutes; refresh tokens rotate and are single-use"
auth=(-H "Authorization: Bearer $token")

# 2. Authenticated call, security and rate-limit headers.
headers=$(curl -s -D - -o /tmp/me.json "${auth[@]}" "$BASE/v1/users/me")
grep -q '^HTTP/1.1 200' <<<"$headers" || fail "GET /v1/users/me: $headers"
for h in Strict-Transport-Security X-Content-Type-Options Content-Security-Policy X-Request-Id RateLimit-Limit; do
  grep -qi "^$h:" <<<"$headers" || fail "header $h missing"
done
grep -qi '^RateLimit-Limit: 300' <<<"$headers" || fail "rate limit is not 300"
grep -qi '^Server:' <<<"$headers" && grep -i '^Server:' <<<"$headers" | grep -qi '[0-9]' && fail "Server header leaks a version"
pass "GET /v1/users/me 200 with security and RateLimit headers"

# 3. Errors: no token, wrong role.
[ "$(status "$BASE/v1/users/me")" = 401 ] || fail "no token is not 401"
ct=$(curl -s -o /dev/null -w '%{content_type}' "$BASE/v1/users/me")
[ "$ct" = application/problem+json ] || fail "401 is $ct"
[ "$(status "${auth[@]}" "$BASE/v1/admin/connectors")" = 403 ] || fail "creator reached an admin endpoint"
pass "401 problem+json without a token, 403 for a missing role"

# 4. Upload flow: core-api -> MinIO presigned PUT -> complete -> media-worker
#    (ClamAV scan, FFmpeg HLS) -> published, playable through the gateway.
upload() { # file -> video id
  local size up vid url
  size=$(stat -c %s "$1")
  up=$(curl -sf "${auth[@]}" -H "Idempotency-Key: $(cat /proc/sys/kernel/random/uuid)" \
    -H 'Content-Type: application/json' -d "{\"content_type\":\"video/mp4\",\"size_bytes\":$size,\"caption\":\"smoke test\"}" \
    "$BASE/v1/videos/uploads") || fail "POST /v1/videos/uploads"
  vid=$(jq -r .video_id <<<"$up"); url=$(jq -r .upload_url <<<"$up")
  [ "$(status -X PUT -H 'Content-Type: video/mp4' --data-binary @"$1" "$url")" = 200 ] || fail "PUT to MinIO presigned URL"
  [ "$(status -X POST "${auth[@]}" "$BASE/v1/videos/$vid/complete")" = 202 ] || fail "complete upload"
  echo "$vid"
}
wait_state() { # video id, wanted state -> video JSON
  local v state
  for _ in $(seq 1 90); do
    v=$(curl -sf "${auth[@]}" "$BASE/v1/videos/$1"); state=$(jq -r .state <<<"$v")
    [ "$state" = "$2" ] && { echo "$v"; return; }
    sleep 2
  done
  fail "video $1 is $state, wanted $2"
}
vid=$(upload backend/internal/media/testdata/clip.mp4)
video=$(wait_state "$vid" published)
hls=$(jq -r .playback.hls_url <<<"$video"); thumb=$(jq -r .playback.thumbnail_url <<<"$video")
[ "$(status "$hls")" = 200 ] || fail "HLS playlist $hls"
curl -sf "$hls" | grep -q '^360p/index.m3u8$' || fail "master playlist has no 360p rendition"
[ "$(status "${hls%master.m3u8}360p/seg_0000.ts")" = 200 ] || fail "first HLS segment"
[ "$(status "$thumb")" = 200 ] || fail "thumbnail $thumb"
[ "$(status "$BASE/media/videos/")" != 200 ] || fail "media bucket listing is open"
pass "upload: presigned PUT, complete, scanned and transcoded, published, HLS and thumbnail served"
junk=$(mktemp); head -c 4096 /dev/urandom >"$junk"
video=$(wait_state "$(upload "$junk")" rejected)
[ "$(jq -r .reject_reason <<<"$video")" = unreadable ] || fail "junk upload rejected for the wrong reason"
pass "upload: a file that is not a video is rejected"
# The real ClamAV container (not the unit tests' fake clamd) must catch the
# EICAR test file; the original goes to the restricted bucket only.
eicar=$(mktemp)
printf '%s' 'X5O!P%@AP[4\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*' >"$eicar"
vid=$(upload "$eicar")
video=$(wait_state "$vid" rejected)
[ "$(jq -r .reject_reason <<<"$video")" = infected ] || fail "EICAR upload rejected as $(jq -r .reject_reason <<<"$video"), wanted infected"
key=$("${COMPOSE[@]}" exec -T postgres psql -U postgres -d loop -qtA -c "SELECT object_key FROM content.videos WHERE id = '$vid'")
[[ $key =~ ^[0-9a-zA-Z/._-]+$ ]] || fail "object key for $vid: '$key'"
"${COMPOSE[@]}" run --rm --no-deps -T --entrypoint sh minio-init -c '
  export MC_CONFIG_DIR=/tmp/mc
  mc alias set loop http://minio:9000 "$(cat /run/secrets/root-user)" "$(cat /run/secrets/root-password)" >/dev/null &&
  mc stat "loop/restricted/$1" >/dev/null && ! mc stat "loop/quarantine/$1" >/dev/null 2>&1 &&
  ! mc stat "loop/originals/$1" >/dev/null 2>&1' sh "$key" || fail "EICAR original is not only in the restricted bucket"
pass "upload: ClamAV catches the EICAR test file; the original is kept in restricted storage only"
# The visual classifier stand-in (dev-classifier, ADR 0057): a mostly
# magenta clip is held for a moderator, a mostly orange one is published
# with a review in the queue.
wait_state "$(upload infra/compose/testdata/classifier-hold-test.mp4)" in_review >/dev/null
vid=$(upload infra/compose/testdata/classifier-review-test.mp4)
wait_state "$vid" published >/dev/null
n=$("${COMPOSE[@]}" exec -T postgres psql -U postgres -d loop -qtA -c \
  "SELECT count(*) FROM moderation.reports WHERE target_id = '$vid' AND reason = 'Automated review: visual classifier'")
[ "$n" = 1 ] || fail "no classifier review queued for $vid (found $n)"
pass "upload: the classifier stand-in holds a flagged clip and queues a borderline one for review"

# 5. Docs are behind sign-in at the gateway.
loc=$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' "$BASE/docs/")
[[ $loc == "302 "*"/oauth2/start"* ]] || fail "/docs/ without a session: $loc"
[ "$(status "${auth[@]}" "$BASE/openapi/v1.json")" = 302 ] || fail "/openapi/v1.json bypassed the sign-in proxy"
pass "/docs and /openapi need a staff sign-in"

# 6. Hardening of the services built here.
for svc in core-api minio oauth2-proxy web-client admin-portal finance-portal helpdesk-portal business-portal; do
  id=$("${COMPOSE[@]}" ps -q "$svc")
  read -r user ro <<<"$(docker inspect -f '{{.Config.User}} {{.HostConfig.ReadonlyRootfs}}' "$id")"
  [ "$ro" = true ] || fail "$svc root filesystem is writable"
  case "$user" in ""|0|root|0:*|root:*) fail "$svc runs as root";; esac
done
pass "core-api, minio, oauth2-proxy and the frontends: non-root, read-only root filesystem"

# 7. No secret value appears in any container's environment or labels.
values=$("${COMPOSE[@]}" exec -T vault-agent sh -c 'find /secrets -type f ! -name "*.crt" ! -name "*.acl" ! -name "*.conf" ! -name "*.issued" ! -name "*-dsn" ! -name "*.key" -exec cat {} \; -exec echo \;' | sort -u | awk 'length($0) >= 16')
for id in $("${COMPOSE[@]}" ps -aq); do
  cfg=$(docker inspect -f '{{json .Config.Env}} {{json .Config.Labels}} {{json .Config.Cmd}} {{json .Config.Entrypoint}}' "$id")
  while read -r v; do
    [ -z "$v" ] || ! grep -qF -- "$v" <<<"$cfg" || fail "a secret value is visible in $(docker inspect -f '{{.Name}}' "$id")"
  done <<<"$values"
done
pass "no secret value in any container's environment, command or labels"

# 8. Frontends answer with a strict Content-Security-Policy.
for url in http://127.0.0.1:3000/ http://127.0.0.1:3001/ http://127.0.0.1:3002/ http://127.0.0.1:3003/ http://127.0.0.1:3004/; do
  h=$(curl -s -D - -o /dev/null "$url")
  grep -qi "^content-security-policy:.*frame-ancestors 'none'" <<<"$h" || fail "$url has no strict CSP"
  grep -qi '^x-content-type-options: nosniff' <<<"$h" || fail "$url has no nosniff"
done
pass "web client and portals serve with a strict CSP"

# 9. The audit log's hash chain verifies, and the app role can only read and
#    append to it.
"${COMPOSE[@]}" exec -T core-api /core-api audit-verify >/dev/null || fail "audit chain verification"
grants=$("${COMPOSE[@]}" exec -T postgres sh -c 'psql -U "$POSTGRES_USER" -d loop -At' <<'SQL'
SELECT string_agg(privilege_type, ',' ORDER BY privilege_type) FROM information_schema.role_table_grants
WHERE table_schema = 'audit' AND table_name = 'events' AND grantee = 'loop_app';
SQL
)
[ "$grants" = "INSERT,SELECT" ] || fail "loop_app has $grants on audit.events (want INSERT,SELECT)"
pass "audit chain intact; loop_app may only read and append"

# 10. Prometheus scrapes core-api, and the integrity checks report healthy.
prom() { "${COMPOSE[@]}" exec -T prometheus /bin/promtool query instant http://localhost:9090 "$1"; }
for i in $(seq 1 30); do
  prom 'up{job="core-api"} == 1' | grep -q core-api && break
  [ "$i" -lt 30 ] || fail "prometheus is not scraping core-api"
  sleep 2
done
for i in $(seq 1 30); do
  prom 'loop_audit_chain_intact == 1' | grep -q core-api && prom 'loop_ledger_unbalanced_entries == 0' | grep -q core-api && break
  [ "$i" -lt 30 ] || fail "audit or ledger health metrics are missing or unhealthy"
  sleep 2
done
pass "prometheus scrapes core-api; audit chain and ledger metrics healthy"

# 11. Live (ADR 0020): a stream key publishes over RTMPS, the stream goes live
#     with LL-HLS playback through the gateway, unknown or used keys are
#     refused, and ending the stream disconnects the encoder (test encoder:
#     infra/compose/dev-encoder.sh).
ENCODER=(bash "$(dirname "$0")/dev-encoder.sh")
token=$(curl -sf "$TOKEN_URL" -d grant_type=password -d client_id=loop-dev-cli -d username=creator \
  --data-urlencode "password=$(secret keycloak-init/creator-password)" | jq -r .access_token)
auth=(-H "Authorization: Bearer $token")
setup=$(curl -sf "${auth[@]}" -H "Idempotency-Key: $(cat /proc/sys/kernel/random/uuid)" -H 'Content-Type: application/json' \
  -d '{"title":"Smoke test live","topic":"test"}' "$BASE/v1/live/streams") || fail "create a live stream"
stream=$(jq -r .stream.id <<<"$setup")
key=$(jq -r .stream_key <<<"$setup")
[ "$(jq -r .ingest_url <<<"$setup")" = rtmps://localhost:1936/app ] || fail "the ingest URL is not RTMPS"
echo | openssl s_client -connect 127.0.0.1:1936 -servername localhost -verify_return_error \
  -CAfile <(secret live-tls/ca.crt) >/dev/null 2>&1 || fail "the RTMPS certificate does not verify"
"${ENCODER[@]}" try lk_unknown && fail "an unknown stream key was accepted"
"${ENCODER[@]}" start "$key" loop-smoke-encoder || fail "start the test encoder"
trap '"${ENCODER[@]}" stop loop-smoke-encoder' EXIT
for i in $(seq 1 30); do
  [ "$(curl -sf "${auth[@]}" "$BASE/v1/live/streams/$stream" | jq -r .status)" = live ] && break
  [ "$i" -lt 30 ] || fail "the stream did not go live"
  sleep 1
done
hls=$(curl -sf "${auth[@]}" "$BASE/v1/live/streams/$stream" | jq -r .playback.hls_url)
[ "$hls" = "$BASE/live/app/$stream/llhls.m3u8" ] || fail "unexpected playback URL $hls"
for i in $(seq 1 30); do
  chunklist=$(curl -sf "$hls" | grep -m1 '^chunklist_0' || true)
  [ -n "$chunklist" ] && break
  [ "$i" -lt 30 ] || fail "no LL-HLS playlist at $hls"
  sleep 1
done
curl -sf "${hls%/*}/$chunklist" | grep -q '^#EXT-X-PART:' || fail "the LL-HLS chunklist has no parts"
curl -sf -X POST "${auth[@]}" "$BASE/v1/live/streams/$stream/end" | jq -e '.status == "ended"' >/dev/null || fail "end the stream"
for i in $(seq 1 15); do
  docker inspect loop-smoke-encoder >/dev/null 2>&1 || break
  [ "$i" -lt 15 ] || fail "ending the stream did not disconnect the encoder"
  sleep 1
done
"${ENCODER[@]}" try "$key" && fail "a used stream key was accepted again"
pass "live: RTMPS publish with a stream key, LL-HLS through the gateway, end disconnects, keys single-use"

# 12. Email notices (ADR 0030): an enforcement event reaches the user's
#     address through the relay (Mailpit) over STARTTLS with a login, once.
#     The event goes into the outbox directly, as moderation would write it.
mail_api=http://127.0.0.1:8025/api/v1
creator_id=$("${COMPOSE[@]}" exec -T postgres psql -U postgres -d loop -qtA -c "SELECT id FROM users.users WHERE handle = 'creator'")
tag="smoke-$(cat /proc/sys/kernel/random/uuid)"
"${COMPOSE[@]}" exec -T postgres psql -U postgres -d loop -q -c "INSERT INTO platform.outbox (id, subject, payload, created_at)
  VALUES (gen_random_uuid(), 'content.removed', jsonb_build_object('video_id', gen_random_uuid(), 'creator_id', '$creator_id'::uuid, 'reason', '$tag'), now())"
for i in $(seq 1 30); do
  msg=$(curl -sf --noproxy '*' "$mail_api/search?query=$tag" | jq -r '.messages[0].ID // empty')
  [ -n "$msg" ] && break
  [ "$i" -lt 30 ] || fail "no email notice reached the relay"
  sleep 1
done
curl -sf --noproxy '*' "$mail_api/message/$msg" | jq -e '.To[0].Address == "creator@loop.test" and .Subject == "Your video was removed from Loop"' >/dev/null ||
  fail "unexpected email notice"
curl -sf --noproxy '*' "$mail_api/message/$msg/headers" | jq -e '.Received[0] | contains("ESMTPSA")' >/dev/null ||
  fail "the email notice was not sent over STARTTLS with a login"
pass "email: enforcement notice sent through the relay with STARTTLS and a login"

# 13. Push (ADR 0031): a registered device gets activity through FCM, here
#     the dev-fcm stand-in, which checks core-api's signed token request
#     against the test service account in Vault.
device=$(cat /proc/sys/kernel/random/uuid)
push_token="smoke-$(cat /proc/sys/kernel/random/uuid)"
curl -sf -o /dev/null -X PUT "${auth[@]}" -H 'Content-Type: application/json' \
  -d "{\"token\":\"$push_token\",\"platform\":\"android\"}" "$BASE/v1/push/devices/$device" || fail "register a push device"
"${COMPOSE[@]}" exec -T postgres psql -U postgres -d loop -q -c "INSERT INTO platform.outbox (id, subject, payload, created_at)
  VALUES (gen_random_uuid(), 'user.followed', jsonb_build_object('follower_id', gen_random_uuid(), 'followee_id', '$creator_id'::uuid), now())"
for i in $(seq 1 30); do
  [ "$(curl -sf --noproxy '*' "http://127.0.0.1:4004/messages?token=$push_token" | jq 'length')" = 1 ] && break
  [ "$i" -lt 30 ] || fail "no push reached FCM"
  sleep 1
done
curl -sf --noproxy '*' "http://127.0.0.1:4004/messages?token=$push_token" | jq -e '.[0].title == "New follower" and .[0].data.kind == "follow"' >/dev/null ||
  fail "unexpected push"
curl -sf -o /dev/null -X DELETE "${auth[@]}" "$BASE/v1/push/devices/$device" || fail "unregister the push device"
pass "push: a registered device gets activity through FCM (service-account login); sign-out removes it"

# 14. Live events (ADR 0032): an open stream through the gateway starts with
#     ready and receives a new notification at once (no proxy buffering).
events_out=$(mktemp)
curl -sN --max-time 15 "${auth[@]}" "$BASE/v1/events" >"$events_out" &
events_pid=$!
for i in $(seq 1 20); do grep -q '^event: ready' "$events_out" && break; [ "$i" -lt 20 ] || fail "no ready event on /v1/events"; sleep 0.5; done
"${COMPOSE[@]}" exec -T postgres psql -U postgres -d loop -q -c "INSERT INTO platform.outbox (id, subject, payload, created_at)
  VALUES (gen_random_uuid(), 'user.followed', jsonb_build_object('follower_id', gen_random_uuid(), 'followee_id', '$creator_id'::uuid), now())"
for i in $(seq 1 20); do grep -q '^event: notification' "$events_out" && break; [ "$i" -lt 20 ] || fail "no live notification on /v1/events"; sleep 0.5; done
grep -A1 '^event: notification' "$events_out" | grep -q '"kind":"follow"' || fail "unexpected live event: $(cat "$events_out")"
kill "$events_pid" 2>/dev/null || true
rm -f "$events_out"
pass "live events: the stream passes the gateway unbuffered and delivers a new notification"

# 15. Coins (ADR 0034): buy a birr pack through the fake provider's
#     checkout page (dev-pay), which posts a signed webhook to core-api
#     through its own network; the wallet and the ledger show the coins.
before=$(curl -sf "${auth[@]}" "$BASE/v1/coins/wallet" | jq .coins)
pack=$(curl -sf "${auth[@]}" "$BASE/v1/coins/packs?currency=ETB" | jq -r '.items[] | select(.coins == 70) | .id')
[ -n "$pack" ] || fail "no 70-coin ETB pack on the price list"
purchase=$(curl -sf "${auth[@]}" -H "Idempotency-Key: $(cat /proc/sys/kernel/random/uuid)" -H 'Content-Type: application/json' \
  -d "{\"pack_id\":\"$pack\"}" "$BASE/v1/coins/purchases") || fail "start a coin purchase"
checkout=$(jq -r .checkout_url <<<"$purchase")
[[ $checkout == http://localhost:4005/checkout?* ]] || fail "unexpected checkout page: $checkout"
query=${checkout#*\?}
curl -sf --noproxy '*' "http://127.0.0.1:4005/checkout?$query" | grep -q 'Pay (test)' || fail "dev-pay checkout page"
ref=$(sed -n 's/.*ref=\([^&]*\).*/\1/p' <<<"$query")
curl -sf --noproxy '*' -o /dev/null -d "ref=$ref" -d currency=ETB -d amount=15900 -d result=paid http://127.0.0.1:4005/pay || fail "pay on dev-pay"
pid=$(jq -r .id <<<"$purchase")
curl -sf "${auth[@]}" "$BASE/v1/coins/purchases/$pid" | jq -e '.status == "completed"' >/dev/null || fail "purchase not completed"
after=$(curl -sf "${auth[@]}" "$BASE/v1/coins/wallet" | jq .coins)
[ "$after" -eq $((before + 70)) ] || fail "wallet went from $before to $after, want +70"
[ "$(status -X POST -H 'Content-Type: application/json' -d '{}' "$BASE/webhooks/payments/fake")" = 401 ] || fail "unsigned webhook accepted"
pass "coins: bought 70 coins for 159 ETB through the test checkout; unsigned webhooks are refused"

echo "smoke test passed"
