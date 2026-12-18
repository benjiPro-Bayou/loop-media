#!/usr/bin/env bash
# Checks the phone's RTMP publisher (modules/loop-live, ADR 0020 phone
# publishing) on the JVM: streams 6 seconds of H.264 + AAC to an FFmpeg
# RTMP listener and checks what arrived. Needs java, javac and ffmpeg.
# Usage: scripts/rtmp-check.sh [rtmp-url] (default: a local FFmpeg listener)
set -euo pipefail
here="$(cd "$(dirname "$0")/.." && pwd)"
work="$(mktemp -d)"
trap 'kill "${listener:-}" 2>/dev/null || true; rm -rf "$work"' EXIT
src="$here/modules/loop-live/android/src/main/java/expo/modules/looplive"

ffmpeg -loglevel error -f lavfi -i "testsrc2=size=720x1280:rate=30" -t "${RTMP_CHECK_SECONDS:-6}" \
  -c:v libx264 -profile:v baseline -g 60 -bf 0 -x264-params aud=1 -bsf:v h264_mp4toannexb -f h264 "$work/v.h264"
ffmpeg -loglevel error -f lavfi -i "sine=frequency=440:sample_rate=44100" -t "${RTMP_CHECK_SECONDS:-6}" -ac 1 -c:a aac -b:a 128k -f adts "$work/a.aac"

javac -d "$work/classes" "$src/Flv.java" "$src/Amf0.java" "$src/RtmpPublisher.java" "$src/Bitrate.java" \
  "$here/modules/loop-live/test/RtmpPublishCheck.java" "$here/modules/loop-live/test/BitrateCheck.java"
java -cp "$work/classes" expo.modules.looplive.BitrateCheck

url="${1:-}"
if [ -z "$url" ]; then
  port=$((20000 + RANDOM % 10000))
  url="rtmp://127.0.0.1:$port/app"
  ffmpeg -loglevel error -listen 1 -timeout 20 -i "$url/check" -c copy -f flv "$work/out.flv" &
  listener=$!
  sleep 1
fi

java -cp "$work/classes" RtmpPublishCheck "$url" check "$work/v.h264" "$work/a.aac" 30

if [ -n "${listener:-}" ]; then
  wait "$listener"
  listener=
  probe() { ffprobe -v error -select_streams "$1" -count_frames -show_entries "stream=$2" -of csv=p=0 "$work/out.flv"; }
  video="$(probe v codec_name,width,height,nb_read_frames)"
  audio="$(probe a codec_name,sample_rate,nb_read_frames)"
  echo "received video: $video"
  echo "received audio: $audio"
  frames="${video##*,}"
  [[ "$video" == h264,720,1280,* ]] || { echo "unexpected video stream" >&2; exit 1; }
  [[ "$audio" == aac,44100,* ]] || { echo "unexpected audio stream" >&2; exit 1; }
  [ "$frames" -ge 170 ] || { echo "only $frames video frames arrived" >&2; exit 1; }
  # Frames must decode, not just arrive.
  ffmpeg -v error -i "$work/out.flv" -f null - 2>"$work/decode.log"
  if [ -s "$work/decode.log" ]; then cat "$work/decode.log" >&2; exit 1; fi
fi
echo "RTMP publisher check passed"
