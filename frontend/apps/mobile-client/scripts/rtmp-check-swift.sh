#!/usr/bin/env bash
# Checks the iPhone's RTMP publisher (modules/loop-live/ios, ADR 0049) on
# Linux: compiles the Foundation-only Swift files with the official Swift
# image, then streams 6 seconds of H.264 + AAC to an FFmpeg RTMP listener
# and checks what arrived (the twin of scripts/rtmp-check.sh). Also runs
# the Swift Bitrate and AMF0 checks. Needs docker and ffmpeg.
set -euo pipefail
here="$(cd "$(dirname "$0")/.." && pwd)"
mod="$here/modules/loop-live"
image="${SWIFT_IMAGE:-swift:6.1-jammy}"
work="$(mktemp -d)"
trap 'kill "${listener:-}" 2>/dev/null || true; rm -rf "$work"' EXIT

docker run --rm -v "$mod":/src:ro -v "$work":/out -w /src "$image" swiftc -O -o /out/rtmp-check \
  ios/Amf0.swift ios/Flv.swift ios/Bitrate.swift ios/RtmpTransport.swift ios/RtmpPublisher.swift test/swift/main.swift

ffmpeg -loglevel error -f lavfi -i "testsrc2=size=720x1280:rate=30" -t 6 \
  -c:v libx264 -profile:v baseline -g 60 -bf 0 -x264-params aud=1 -bsf:v h264_mp4toannexb -f h264 "$work/v.h264"
ffmpeg -loglevel error -f lavfi -i "sine=frequency=440:sample_rate=44100" -t 6 -ac 1 -c:a aac -b:a 128k -f adts "$work/a.aac"

port=$((20000 + RANDOM % 10000))
url="rtmp://127.0.0.1:$port/app"
ffmpeg -loglevel error -listen 1 -timeout 20 -i "$url/check" -c copy -f flv "$work/out.flv" &
listener=$!
sleep 1
docker run --rm --network host -v "$work":/out "$image" /out/rtmp-check "$url" check /out/v.h264 /out/a.aac 30
wait "$listener" || true
listener=

probe() { ffprobe -v error -select_streams "$1" -count_frames -show_entries "stream=$2" -of csv=p=0 "$work/out.flv"; }
video="$(probe v codec_name,width,height,nb_read_frames)"
audio="$(probe a codec_name,sample_rate,nb_read_frames)"
echo "received video: $video"
echo "received audio: $audio"
[[ "$video" == h264,720,1280,* ]] || { echo "unexpected video stream" >&2; exit 1; }
[[ "$audio" == aac,44100,* ]] || { echo "unexpected audio stream" >&2; exit 1; }
[ "${video##*,}" -ge 170 ] || { echo "only ${video##*,} video frames arrived" >&2; exit 1; }
ffmpeg -v error -i "$work/out.flv" -f null - 2>"$work/decode.log"
if [ -s "$work/decode.log" ]; then cat "$work/decode.log" >&2; exit 1; fi
echo "Swift RTMP publisher check passed"
