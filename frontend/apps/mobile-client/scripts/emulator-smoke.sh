#!/usr/bin/env bash
# CI emulator check of the test APK (android.yml): installs it, opens the
# test-only camera lab with each look, saves screenshots to out/emulator
# and fails if the app crashes, the camera shows nothing, or Mono does not
# turn the picture grey. Then it goes LIVE from the phone (LiveStage) to an
# FFmpeg RTMP listener on the host and checks the stream that arrives:
# H.264 720x1280 plus AAC, a real picture, and the Golden look applied in
# the video itself. (The emulator's camera is a grey checkerboard, so the
# colour checks use Golden's warm shift rather than Mono.) Needs ffmpeg on the host. Usage: emulator-smoke.sh <apk>
set -euo pipefail
apk="$1"
pkg=example.loop.app
out=out/emulator
mkdir -p "$out"
here="$(cd "$(dirname "$0")" && pwd)"

adb install -r -g "$apk"
adb shell pm grant "$pkg" android.permission.CAMERA || true
adb shell pm grant "$pkg" android.permission.RECORD_AUDIO || true
adb logcat -c

shot() { # name query
  adb shell am start -W -a android.intent.action.VIEW -d "'loop://camera-lab$2'" "$pkg" >/dev/null # quoted: the device shell would split at &
  sleep "${3:-8}"
  adb exec-out screencap > "$out/$1.raw"
  adb exec-out screencap -p > "$out/$1.png"
  python3 "$here/screen-stats.py" "$out/$1.raw" > "$out/$1.json"
  echo "::notice title=emulator $1::$(cat "$out/$1.json")"
}

shot plain "" 25
adb shell dumpsys activity activities | grep -m1 -E "mResumedActivity|topResumedActivity" || true
adb shell uiautomator dump /sdcard/ui.xml >/dev/null 2>&1 && echo "::notice title=emulator plain screen::$(adb shell cat /sdcard/ui.xml | grep -o 'text="[^"]\+"' | head -8 | tr '\n' ' ')" || true
shot mono "?filter=mono"
shot golden "?filter=golden&smooth=0.6&brighten=0.5"
shot vignette "?effect=vignette"
shot mirror "?effect=mirror&filter=vivid"
shot pixelate "?effect=pixelate"
shot glow "?effect=glow&filter=pastel"
shot slim "?slim=1&facing=front" 12
shot front-mono "?filter=mono&facing=front"

live() { # name query: stream 8 s from the phone to the host (10.0.2.2)
  adb shell am force-stop "$pkg"
  ffmpeg -loglevel error -y -listen 1 -timeout 120 -i "rtmp://0.0.0.0:1935/app/$1" -t 8 -c copy -f flv "$out/$1.flv" &
  local l=$!
  sleep 1
  adb shell am start -W -a android.intent.action.VIEW -d "'loop://camera-lab?live=1&publish=rtmp%3A%2F%2F10.0.2.2%3A1935%2Fapp&key=$1$2'" "$pkg" >/dev/null
  for _ in $(seq 1 120); do kill -0 "$l" 2>/dev/null || break; sleep 1; done
  adb exec-out screencap -p > "$out/$1.png"
  adb shell uiautomator dump /sdcard/ui.xml >/dev/null 2>&1 && adb shell cat /sdcard/ui.xml | grep -o 'text="[^"]*LIVE[^"]*"' | head -1 > "$out/$1.status" || true
  kill "$l" 2>/dev/null || true
  wait "$l" 2>/dev/null || true
  local info=""
  if [ -s "$out/$1.flv" ]; then
    info="$(ffprobe -v error -count_frames -show_entries stream=codec_name,width,height,nb_read_frames -of compact=p=0 "$out/$1.flv" | tr '\n' ' ')"
    ffmpeg -loglevel error -y -sseof -2 -i "$out/$1.flv" -frames:v 1 -f rawvideo -pix_fmt rgba "$out/$1.rgba" || true
    ffmpeg -loglevel error -y -sseof -2 -i "$out/$1.flv" -frames:v 1 "$out/$1-frame.png" || true
  fi
  if [ -s "$out/$1.rgba" ]; then
    python3 "$here/screen-stats.py" --rgba 720 1280 "$out/$1.rgba" > "$out/$1.json"
  else
    echo '{}' > "$out/$1.json"
  fi
  echo "$info" > "$out/$1.streams"
  echo "::notice title=emulator $1::status $(cat "$out/$1.status" 2>/dev/null) streams $info stats $(cat "$out/$1.json")"
}

live live-plain ""
live live-golden "&filter=golden"

adb logcat -d > "$out/logcat.txt" || true
fail=0
if grep -q "FATAL EXCEPTION" "$out/logcat.txt"; then
  echo "::error title=emulator::the app crashed (see logcat.txt)"; grep -A20 "FATAL EXCEPTION" "$out/logcat.txt" | head -40; fail=1
fi
if ! adb shell pidof "$pkg" >/dev/null; then
  echo "::error title=emulator::the app is not running after the looks"; fail=1
fi
grep -E "ReactNativeJS.*(Error|Exception)|Failed to render" "$out/logcat.txt" | head -20 > "$out/js-errors.txt" || true
if [ -s "$out/js-errors.txt" ]; then
  echo "::warning title=emulator JS errors::$(head -c 900 "$out/js-errors.txt" | tr '\n' ' ')"
fi
python3 - "$out" <<'PY' || fail=1
import json, sys
d = sys.argv[1]
s = {n: json.load(open(f"{d}/{n}.json")) for n in ["plain", "mono", "golden", "vignette", "front-mono"]}
errs = []
if s["plain"]["spread"] < 4:
    errs.append(f"camera picture looks blank: {s['plain']}")
for m in ["mono", "front-mono"]:
    if s[m]["colour"] > 6:
        errs.append(f"{m} is not grey: {s[m]}")
if abs(s["golden"]["r"] - s["plain"]["r"]) + abs(s["golden"]["b"] - s["plain"]["b"]) < 3:
    errs.append(f"golden did not change the colours: {s['golden']} vs {s['plain']}")
for n in ["live-plain", "live-golden"]:
    streams = open(f"{d}/{n}.streams").read()
    if "codec_name=h264|width=720|height=1280" not in streams or "codec_name=aac" not in streams:
        errs.append(f"{n}: phone stream did not arrive as H.264 720x1280 + AAC: {streams.strip() or 'nothing'}")
        continue
    frames = int(streams.split("codec_name=h264|width=720|height=1280|nb_read_frames=")[1].split()[0].split("|")[0])
    # The emulator's software GPU is slow and varies by runner: the same
    # commit sent 65-95 frames on 13 Dec and 30-53 on 18 Dec. 20 frames
    # (2.5 per second) still shows a steady stream; phones send ~240.
    if frames < 20:
        errs.append(f"{n}: only {frames} video frames in 8 s")
    st = json.load(open(f"{d}/{n}.json"))
    if st.get("spread", 0) < 4:
        errs.append(f"{n}: streamed picture looks blank: {st}")
lp, lg = json.load(open(f"{d}/live-plain.json")), json.load(open(f"{d}/live-golden.json"))
if "r" in lp and "r" in lg and (lg["r"] - lg["b"]) - (lp["r"] - lp["b"]) < 5:
    errs.append(f"live-golden: the look is not in the stream: {lg} vs {lp}")
for e in errs:
    print(f"::error title=emulator look check::{e}")
sys.exit(1 if errs else 0)
PY
exit $fail
