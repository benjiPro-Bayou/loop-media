#!/usr/bin/env bash
# CI emulator check of the test APK (android.yml): installs it, opens the
# test-only camera lab with each look, saves screenshots to out/emulator
# and fails if the app crashes, the camera shows nothing, or Mono does not
# turn the picture grey. Usage: emulator-smoke.sh <apk>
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
  adb shell am start -W -a android.intent.action.VIEW -d "loop://camera-lab$2" "$pkg" >/dev/null
  sleep "${3:-8}"
  adb exec-out screencap > "$out/$1.raw"
  adb exec-out screencap -p > "$out/$1.png"
  python3 "$here/screen-stats.py" "$out/$1.raw" > "$out/$1.json"
  echo "::notice title=emulator $1::$(cat "$out/$1.json")"
}

shot plain "" 25
shot mono "?filter=mono"
shot golden "?filter=golden&smooth=0.6&brighten=0.5"
shot vignette "?effect=vignette"
shot mirror "?effect=mirror&filter=vivid"
shot pixelate "?effect=pixelate"
shot glow "?effect=glow&filter=pastel"
shot slim "?slim=1&facing=front" 12
shot front-mono "?filter=mono&facing=front"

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
for e in errs:
    print(f"::error title=emulator look check::{e}")
sys.exit(1 if errs else 0)
PY
exit $fail
