#!/usr/bin/env bash
# Development only: a test LIVE encoder. Publishes a test pattern and tone
# over RTMPS (live-tls, then OvenMediaEngine) with a stream key, from the media-worker
# image's ffmpeg on the stack's private network (ADR 0020). Never part of a
# deployment.
#   bash infra/compose/dev-encoder.sh start <stream-key> [name]   # detached, up to 10 minutes
#   bash infra/compose/dev-encoder.sh try <stream-key>            # 2 s in the foreground; exit 0 if accepted
#   bash infra/compose/dev-encoder.sh stop [name]
set -euo pipefail
COMPOSE=(docker compose -f "${COMPOSE_FILE_PATH:-compose.dev.yml}")
cmd=${1:-}
name=${3:-loop-dev-encoder}
encoder() { # [compose run options...] seconds stream-key
  local n=$#
  local key=${!n} secs=${*: -2:1}
  "${COMPOSE[@]}" run "${@:1:n-2}" --rm --no-deps --entrypoint ffmpeg media-worker -nostdin -loglevel error -re \
    -f lavfi -i testsrc2=size=360x640:rate=25 -f lavfi -i sine=frequency=440 \
    -c:v libx264 -preset veryfast -tune zerolatency -g 25 -c:a aac -t "$secs" -f flv "rtmps://live-tls:1936/app/$key"
}
check_key() { [[ ${1:-} =~ ^[A-Za-z0-9_-]{1,64}$ ]] || { echo "not a stream key" >&2; exit 2; }; }
case $cmd in
  start) check_key "${2:-}"; [[ $name =~ ^[a-z0-9-]+$ ]] || exit 2
    encoder -d --name "$name" 600 "$2" >/dev/null ;;
  try) check_key "${2:-}"; encoder -T 2 "$2" >/dev/null 2>&1 ;;
  stop) name=${2:-loop-dev-encoder}; docker rm -f "$name" >/dev/null 2>&1 || true ;;
  *) echo "usage: $0 start|try|stop ..." >&2; exit 2 ;;
esac
