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

# 4. Upload flow: core-api -> MinIO presigned PUT -> complete.
file=$(mktemp); head -c 4096 /dev/urandom >"$file"
up=$(curl -sf "${auth[@]}" -H "Idempotency-Key: $(cat /proc/sys/kernel/random/uuid)" \
  -H 'Content-Type: application/json' -d '{"content_type":"video/mp4","size_bytes":4096,"caption":"smoke test"}' \
  "$BASE/v1/videos/uploads") || fail "POST /v1/videos/uploads"
vid=$(jq -r .video_id <<<"$up"); url=$(jq -r .upload_url <<<"$up")
[ "$(status -X PUT -H 'Content-Type: video/mp4' --data-binary @"$file" "$url")" = 200 ] || fail "PUT to MinIO presigned URL"
[ "$(status -X POST "${auth[@]}" "$BASE/v1/videos/$vid/complete")" = 202 ] || fail "complete upload"
state=$(curl -sf "${auth[@]}" "$BASE/v1/videos/$vid" | jq -r .state)
[ "$state" = uploaded ] || fail "video state $state"
pass "upload: presigned PUT to MinIO, complete, video is uploaded"

# 5. Docs are behind sign-in at the gateway.
loc=$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' "$BASE/docs/")
[[ $loc == "302 "*"/oauth2/start"* ]] || fail "/docs/ without a session: $loc"
[ "$(status "${auth[@]}" "$BASE/openapi/v1.json")" = 302 ] || fail "/openapi/v1.json bypassed the sign-in proxy"
pass "/docs and /openapi need a staff sign-in"

# 6. Hardening of the services built here.
for svc in core-api minio oauth2-proxy web-client admin-portal finance-portal; do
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
for url in http://127.0.0.1:3000/ http://127.0.0.1:3001/ http://127.0.0.1:3002/; do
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

echo "smoke test passed"
