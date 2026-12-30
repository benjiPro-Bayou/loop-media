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
#   - 18 published videos with captions (English, Amharic and Afaan Oromo,
#     so the For You language match has something to match), through the
#     real upload API
#   - comments from the sample creators on each other's videos
#   - follows and likes between the sample creators, so For You ranks
#   - 700 coins for each sample creator, bought through the test checkout
#     (dev-pay), so gifts and LIVE battles can be tried
#   - earnings credited to each creator in the double-entry ledger
#   - payouts (some pending approval, some approved) and 3 sandbox
#     connectors, through the payments and integrations services
# Needs curl and jq; runs on Linux and macOS (bash 3.2). media-worker
# transcodes the videos, so they play in the apps.
set -euo pipefail
cd "$(dirname "$0")/../.."
COMPOSE=(docker compose -f "${COMPOSE_FILE_PATH:-compose.dev.yml}")
BASE=${LOOP_BASE_URL:-http://localhost:8080}
TAG="#loopsample"
say() { printf '%s\n' "$*"; }
die() { printf 'seed: %s\n' "$*" >&2; exit 1; }
sql() { "${COMPOSE[@]}" exec -T postgres psql -v ON_ERROR_STOP=1 -U postgres -d loop -qtA "$@"; }
. infra/compose/lib.sh # uuid, filesize (Linux and macOS)
# The gateway allows 20 requests a second per address (burst 40); loops
# that call the API many times pause between calls to stay under it.
pace() { sleep 0.1; }

if [ "${1:-}" != "--force" ]; then
  n=$(sql -c "SELECT count(*) FROM content.videos WHERE caption LIKE '%$TAG%'")
  [ "$n" = 0 ] || { say "already seeded ($n sample videos); use --force to add more"; exit 0; }
fi

say "1/7 sample users"
users=$("${COMPOSE[@]}" run --rm -T --no-deps --entrypoint /bin/bash keycloak-init /etc/keycloak-init/seed-users.sh)
idof() { awk -v u="$1" '$1 == u { print $2 }' <<<"$users"; }
for u in maya.okafor leo.martins ana.silva kenji.watanabe finance finance-approver admin; do
  [[ $(idof "$u") =~ ^[0-9a-f-]{36}$ ]] || die "no Keycloak id for $u"
done
password=$("${COMPOSE[@]}" exec -T vault-agent cat /secrets/keycloak-init/creator-password)

# token NAME -> access token. Files, not an associative array: macOS ships
# bash 3.2, which has none.
tokens=$(mktemp -d); work=$(mktemp -d); trap 'rm -rf "$tokens" "$work"' EXIT
token() { cat "$tokens/$1"; }
for u in maya.okafor leo.martins ana.silva kenji.watanabe; do
  t=$(curl -sf "$BASE/auth/realms/loop/protocol/openid-connect/token" -d grant_type=password -d client_id=loop-dev-cli \
    -d "username=$u" --data-urlencode "password=$password" | jq -r .access_token)
  [ -n "$t" ] && [ "$t" != null ] || die "sign in as $u"
  printf %s "$t" >"$tokens/$u"
  curl -sf -H "Authorization: Bearer $t" "$BASE/v1/users/me" >/dev/null || die "create profile for $u"
done

say "2/7 videos"
# Eight looping clips, 6 seconds each: a moving gradient, a bouncing shape
# and a quiet tone. Made with the media-worker image's own ffmpeg, so
# nothing has to be installed. No magenta or orange: the classifier
# stand-in (dev-classifier) would hold those for review.
# first colour|second|third|shape|tone (Hz)
looks=(
  "0x3a7ca5|0x16425b|0xd9dcd6|0x81c3d7|262"
  "0x9c6644|0x3b2417|0xe6ccb2|0xddb892|294"
  "0x3ddc97|0x0b3d2e|0x46b1ff|0xeafff5|330"
  "0x7ec8e3|0x2a3a8f|0xf4d6e2|0xffffff|349"
  "0x58b368|0x103b22|0xd4f28a|0xf6ffe0|392"
  "0x1d2b64|0x0a0a1a|0x8fb8de|0xf8e9a1|220"
  "0x8b5a2b|0x2b140a|0xf5deb3|0xfff4dc|247"
  "0x5b5f97|0x22223b|0xb8b8ff|0xfffffb|277"
)
clip() { # n -> file
  local f="$work/clip$(($1 % ${#looks[@]})).mp4" c0 c1 c2 shape hz
  if [ ! -s "$f" ]; then
    IFS='|' read -r c0 c1 c2 shape hz <<<"${looks[$(($1 % ${#looks[@]}))]}"
    "${COMPOSE[@]}" run --rm -T --no-deps --entrypoint ffmpeg media-worker -nostdin -loglevel error \
      -f lavfi -i "gradients=s=720x1280:d=6:r=30:speed=0.02:c0=$c0:c1=$c1:c2=$c2:n=3:type=radial" \
      -f lavfi -i "color=c=$shape:s=160x160:r=30:d=6" -f lavfi -i "sine=frequency=$hz:duration=6" \
      -filter_complex "[0][1]overlay=x='(W-w)/2+(W-w)/2*sin(2*PI*t/6)':y='(H-h)/2+(H-h)/3*cos(2*PI*t/3)',format=yuv420p[v];[2]volume=0.1[a]" \
      -map '[v]' -map '[a]' -c:v libx264 -preset veryfast -b:v 1500k -c:a aac \
      -movflags frag_keyframe+empty_moov -f mp4 pipe:1 </dev/null >"$f" 2>/dev/null && [ -s "$f" ] ||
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
  "maya.okafor|የቡና ሥነ ሥርዓት በቤታችን፣ ጀበና እና ፈንዲሻ $TAG #ቡና #coffee"
  "maya.okafor|ቀላል የሽሮ ወጥ አሰራር በ15 ደቂቃ $TAG #ምግብ"
  "leo.martins|በአዲስ አበባ መንገዶች ላይ ስኬት ቦርድ $TAG #skate #አዲስአበባ"
  "ana.silva|የኢትዮጵያ ባህላዊ ቀለሞች በውሃ ቀለም $TAG #ስዕል"
  "kenji.watanabe|Bunaa aadaa Oromoo, ganama Finfinnee keessatti $TAG #bunaa"
  "kenji.watanabe|Magaalaa Adaamaa keessa deemsa galgalaa $TAG #imala"
)
videos=()
i=0
for entry in "${captions[@]}"; do
  u=${entry%%|*}; caption=${entry#*|}
  f=$(clip "$i"); size=$(filesize "$f")
  body=$(jq -nc --arg c "$caption" --argjson s "$size" '{content_type:"video/mp4", size_bytes:$s, caption:$c}')
  up=$(curl -sf -H "Authorization: Bearer $(token "$u")" -H "Idempotency-Key: $(uuid)" -H 'Content-Type: application/json' \
    -d "$body" "$BASE/v1/videos/uploads") || die "start upload $i"
  vid=$(jq -r .video_id <<<"$up"); url=$(jq -r .upload_url <<<"$up")
  curl -sf -X PUT -H 'Content-Type: video/mp4' --data-binary @"$f" "$url" -o /dev/null || die "upload $i to object storage"
  curl -sf -X POST -H "Authorization: Bearer $(token "$u")" "$BASE/v1/videos/$vid/complete" -o /dev/null || die "complete upload $i"
  videos+=("$vid|$u")
  i=$((i + 1))
done
# media-worker scans and transcodes each upload; core-api then publishes it.
for v in "${videos[@]}"; do
  vid=${v%%|*}; owner=${v#*|}; state=""
  for _ in $(seq 1 120); do
    state=$(curl -sf -H "Authorization: Bearer $(token "$owner")" "$BASE/v1/videos/$vid" | jq -r .state) || state=""
    [ "$state" = published ] && break
    [ "$state" = rejected ] && die "video $vid was rejected by the media pipeline"
    sleep 2
  done
  [ "$state" = published ] || die "video $vid not published after 4 minutes (state: $state); is media-worker running?"
done
say "   ${#videos[@]} videos transcoded and published"

say "3/7 comments"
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
    curl -sf -H "Authorization: Bearer $(token "$u")" -H "Idempotency-Key: $(uuid)" -H 'Content-Type: application/json' \
      -d "$body" "$BASE/v1/videos/$vid/comments" -o /dev/null || die "comment on $vid"
    c=$((c + 1))
  done
done
say "   $c comments"

say "4/7 follows and likes"
f=0
for u in maya.okafor leo.martins ana.silva kenji.watanabe; do
  for o in maya.okafor leo.martins ana.silva kenji.watanabe; do
    [ "$u" = "$o" ] && continue
    curl -sf -X PUT -H "Authorization: Bearer $(token "$u")" "$BASE/v1/users/$(idof "$o")/follow" -o /dev/null || die "$u follow $o"
    pace
    f=$((f + 1))
  done
done
l=0
n=0
for v in "${videos[@]}"; do
  vid=${v%%|*}; owner=${v#*|}
  k=0
  for u in maya.okafor leo.martins ana.silva kenji.watanabe; do
    [ "$u" = "$owner" ] && continue
    k=$((k + 1)); [ $(((n + k) % 4)) = 0 ] && continue # uneven, so some videos rank higher
    curl -sf -X PUT -H "Authorization: Bearer $(token "$u")" "$BASE/v1/videos/$vid/like" -o /dev/null || die "$u like $vid"
    pace
    l=$((l + 1))
  done
  n=$((n + 1))
done
say "   $f follows, $l likes"

say "5/7 coins"
pack=$(curl -sf -H "Authorization: Bearer $(token maya.okafor)" "$BASE/v1/coins/packs?currency=ETB" |
  jq -r '[.items[] | select(.coins <= 700)] | max_by(.coins) | "\(.id) \(.coins) \(.price.minor_units)"') || die "coin packs"
read -r pack_id pack_coins pack_minor <<<"$pack"
[ -n "$pack_id" ] && [ "$pack_id" != null ] || die "no ETB coin pack"
for u in maya.okafor leo.martins ana.silva kenji.watanabe; do
  bought=0
  while [ "$bought" -lt 700 ]; do
    p=$(curl -sf -H "Authorization: Bearer $(token "$u")" -H "Idempotency-Key: $(uuid)" -H 'Content-Type: application/json' \
      -d "{\"pack_id\":\"$pack_id\"}" "$BASE/v1/coins/purchases") || die "start coin purchase for $u"
    ref=$(jq -r .checkout_url <<<"$p" | sed -n 's/.*ref=\([^&]*\).*/\1/p')
    curl -sf --noproxy '*' -o /dev/null -d "ref=$ref" -d currency=ETB -d "amount=$pack_minor" -d result=paid \
      http://127.0.0.1:4005/pay || die "pay for $u on dev-pay"
    bought=$((bought + pack_coins))
    pace
  done
done
say "   about 700 coins each, in $pack_coins-coin packs"

say "6/7 earnings"
amounts=(254300 98750 41200 312000)
k=0
for u in maya.okafor leo.martins ana.silva kenji.watanabe; do
  bash infra/compose/dev-credit.sh "$(idof "$u")" USD "${amounts[$k]}" >/dev/null
  k=$((k + 1))
done
bash infra/compose/dev-credit.sh "$(idof creator)" USD 150000 >/dev/null
say "   credited 5 creators"

say "7/7 payouts and connectors"
"${COMPOSE[@]}" --profile tools run --rm -T --no-deps dev-seed \
  -finance "$(idof finance)" -approver "$(idof finance-approver)" -admin "$(idof admin)" \
  -payee "$(idof maya.okafor)" -payee "$(idof leo.martins)" -payee "$(idof ana.silva)" -payee "$(idof kenji.watanabe)" |
  sed 's/^/   /'

say "done. Sign in as maya.okafor, leo.martins, ana.silva or kenji.watanabe with the creator password:"
say "   docker compose -f compose.dev.yml exec vault-agent cat /secrets/keycloak-init/creator-password"
