#!/usr/bin/env bash
# Development only: fills a running development stack with sample data so
# every screen has something to show. Never part of a deployment.
#
#   bash infra/compose/seed.sh          # once; does nothing if already seeded
#   bash infra/compose/seed.sh --force  # add another batch
#
# What it makes:
#   - 4 sample creators (maya.okafor, leo.martins, ana.silva, kenji.watanabe)
#     who sign in with the development creator's password from Vault
#   - 12 published videos with captions, through the real upload API
#   - comments from the sample creators on each other's videos
#   - earnings credited to each creator in the double-entry ledger
#   - payouts (some pending approval, some approved) and 3 sandbox
#     connectors, through the payments and integrations services
# Needs curl and jq. If ffmpeg is installed each video is its own 4-second
# clip; otherwise every video is the 2-second test clip. media-worker
# transcodes them, so they play in the apps.
set -euo pipefail
cd "$(dirname "$0")/../.."
COMPOSE=(docker compose -f "${COMPOSE_FILE_PATH:-compose.dev.yml}")
BASE=${LOOP_BASE_URL:-http://localhost:8080}
TAG="#loopsample"
say() { printf '%s\n' "$*"; }
die() { printf 'seed: %s\n' "$*" >&2; exit 1; }
sql() { "${COMPOSE[@]}" exec -T postgres psql -v ON_ERROR_STOP=1 -U postgres -d loop -qtA "$@"; }
uuid() { cat /proc/sys/kernel/random/uuid; }

if [ "${1:-}" != "--force" ]; then
  n=$(sql -c "SELECT count(*) FROM content.videos WHERE caption LIKE '%$TAG%'")
  [ "$n" = 0 ] || { say "already seeded ($n sample videos); use --force to add more"; exit 0; }
fi

say "1/5 sample users"
users=$("${COMPOSE[@]}" run --rm -T --no-deps --entrypoint /bin/bash keycloak-init /etc/keycloak-init/seed-users.sh)
idof() { awk -v u="$1" '$1 == u { print $2 }' <<<"$users"; }
for u in maya.okafor leo.martins ana.silva kenji.watanabe finance finance-approver admin; do
  [[ $(idof "$u") =~ ^[0-9a-f-]{36}$ ]] || die "no Keycloak id for $u"
done
password=$("${COMPOSE[@]}" exec -T vault-agent cat /secrets/keycloak-init/creator-password)

declare -A token
for u in maya.okafor leo.martins ana.silva kenji.watanabe; do
  t=$(curl -sf "$BASE/auth/realms/loop/protocol/openid-connect/token" -d grant_type=password -d client_id=loop-dev-cli \
    -d "username=$u" --data-urlencode "password=$password" | jq -r .access_token)
  [ -n "$t" ] && [ "$t" != null ] || die "sign in as $u"
  token[$u]=$t
  curl -sf -H "Authorization: Bearer $t" "$BASE/v1/users/me" >/dev/null || die "create profile for $u"
done

say "2/5 videos"
work=$(mktemp -d); trap 'rm -rf "$work"' EXIT
clip() { # n -> file
  local f="$work/clip$1.mp4"
  if command -v ffmpeg >/dev/null; then
    local hues=(0 60 120 200 280 330)
    ffmpeg -loglevel error -f lavfi -i "color=c=0x1a1917:s=720x1280:d=4,hue=h=${hues[$(($1 % 6))]}" \
      -f lavfi -i "sine=frequency=$((220 + $1 * 40)):duration=4" -shortest -c:v libx264 -pix_fmt yuv420p -c:a aac "$f"
  else
    cp backend/internal/media/testdata/clip.mp4 "$f" # a real 2-second clip
  fi
  echo "$f"
}
captions=(
  "maya.okafor|Morning light over the harbour, shot on a 15-minute walk $TAG #citywalk"
  "maya.okafor|Three-ingredient flatbread that actually works $TAG #cooking"
  "maya.okafor|Trying the viral pasta so you don't have to $TAG #food"
  "leo.martins|Kickflip progress, week 6. Still landing primo $TAG #skate"
  "leo.martins|Rainy session at the bowl $TAG #skate #rain"
  "leo.martins|How I clean my bearings in 60 seconds $TAG #howto"
  "ana.silva|Watercolour sky in four layers $TAG #art #watercolor"
  "ana.silva|Sketchbook tour, autumn edition $TAG #sketchbook"
  "ana.silva|Mixing greens without buying green paint $TAG #art"
  "kenji.watanabe|Tiny apartment, big plants: my shelf setup $TAG #plants"
  "kenji.watanabe|Repotting a 10-year-old monstera $TAG #plants #diy"
  "kenji.watanabe|Night train from Osaka, window seat $TAG #travel"
)
videos=()
i=0
for entry in "${captions[@]}"; do
  u=${entry%%|*}; caption=${entry#*|}
  f=$(clip "$i"); size=$(stat -c %s "$f")
  body=$(jq -nc --arg c "$caption" --argjson s "$size" '{content_type:"video/mp4", size_bytes:$s, caption:$c}')
  up=$(curl -sf -H "Authorization: Bearer ${token[$u]}" -H "Idempotency-Key: $(uuid)" -H 'Content-Type: application/json' \
    -d "$body" "$BASE/v1/videos/uploads") || die "start upload $i"
  vid=$(jq -r .video_id <<<"$up"); url=$(jq -r .upload_url <<<"$up")
  curl -sf -X PUT -H 'Content-Type: video/mp4' --data-binary @"$f" "$url" -o /dev/null || die "upload $i to object storage"
  curl -sf -X POST -H "Authorization: Bearer ${token[$u]}" "$BASE/v1/videos/$vid/complete" -o /dev/null || die "complete upload $i"
  videos+=("$vid|$u")
  i=$((i + 1))
done
# media-worker scans and transcodes each upload; core-api then publishes it.
for v in "${videos[@]}"; do
  vid=${v%%|*}; owner=${v#*|}; state=""
  for _ in $(seq 1 120); do
    state=$(curl -sf -H "Authorization: Bearer ${token[$owner]}" "$BASE/v1/videos/$vid" | jq -r .state) || state=""
    [ "$state" = published ] && break
    [ "$state" = rejected ] && die "video $vid was rejected by the media pipeline"
    sleep 2
  done
  [ "$state" = published ] || die "video $vid not published after 4 minutes (state: $state); is media-worker running?"
done
say "   ${#videos[@]} videos transcoded and published"

say "3/5 comments"
lines=("This is so good" "Saving this for later" "How long did this take?" "The colours here!" "Okay I need to try this"
  "Underrated post" "Wait, do a part two" "Love the sound on this one")
c=0
for v in "${videos[@]}"; do
  vid=${v%%|*}; owner=${v#*|}
  k=0
  for u in maya.okafor leo.martins ana.silva kenji.watanabe; do
    [ "$u" = "$owner" ] && continue
    k=$((k + 1)); [ $(((c + k) % 3)) = 0 ] && continue # not everyone comments on everything
    body=$(jq -nc --arg b "${lines[$(((c + k) % ${#lines[@]}))]}" '{body:$b}')
    curl -sf -H "Authorization: Bearer ${token[$u]}" -H "Idempotency-Key: $(uuid)" -H 'Content-Type: application/json' \
      -d "$body" "$BASE/v1/videos/$vid/comments" -o /dev/null || die "comment on $vid"
    c=$((c + 1))
  done
done
say "   $c comments"

say "4/5 earnings"
amounts=(254300 98750 41200 312000)
k=0
for u in maya.okafor leo.martins ana.silva kenji.watanabe; do
  bash infra/compose/dev-credit.sh "$(idof "$u")" USD "${amounts[$k]}" >/dev/null
  k=$((k + 1))
done
bash infra/compose/dev-credit.sh "$(idof creator)" USD 150000 >/dev/null
say "   credited 5 creators"

say "5/5 payouts and connectors"
"${COMPOSE[@]}" --profile tools run --rm -T dev-seed \
  -finance "$(idof finance)" -approver "$(idof finance-approver)" -admin "$(idof admin)" \
  -payee "$(idof maya.okafor)" -payee "$(idof leo.martins)" -payee "$(idof ana.silva)" -payee "$(idof kenji.watanabe)" |
  sed 's/^/   /'

say "done. Sign in as maya.okafor, leo.martins, ana.silva or kenji.watanabe with the creator password:"
say "   docker compose -f compose.dev.yml exec vault-agent cat /secrets/keycloak-init/creator-password"
