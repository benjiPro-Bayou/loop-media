#!/usr/bin/env bash
# Smoke test of the offline demo APK on a running emulator (CI: Android 14,
# API 34). Installs it, opens it, checks the Welcome screen, taps "Log in",
# checks the feed shows sample videos, and fails on any crash. Leaves a
# screenshot, the UI dumps and logcat in smoke/.
# Usage: android-smoke.sh <apk>
set -euo pipefail
apk=$1
pkg=example.loop.app.demo
mkdir -p smoke
adb wait-for-device
adb logcat -c
adb install -r "$apk"
adb shell monkey -p "$pkg" -c android.intent.category.LAUNCHER 1 >/dev/null

# Waits up to $2 seconds for text $1 on screen; saves the UI dump as smoke/$3.xml.
wait_for() {
  for _ in $(seq 1 "$2"); do
    adb shell uiautomator dump /sdcard/ui.xml >/dev/null 2>&1 || true
    adb pull /sdcard/ui.xml "smoke/$3.xml" >/dev/null 2>&1 || true
    if grep -q "$1" "smoke/$3.xml" 2>/dev/null; then return 0; fi
    if ! adb shell pidof "$pkg" >/dev/null; then echo "::error::the app is not running (crashed?)"; return 1; fi
    sleep 1
  done
  echo "::error::'$1' did not appear within $2 s"
  return 1
}

# Taps the centre of the first element whose text or content-desc is $1.
tap() {
  local b
  b=$(grep -o "[^>]*\(text\|content-desc\)=\"$1\"[^>]*" "smoke/$2.xml" | grep -o 'bounds="[^"]*"' | head -1 | grep -o '[0-9]\+')
  set -- $b
  adb shell input tap $(( ($1 + $3) / 2 )) $(( ($2 + $4) / 2 ))
}

status=0
{
  wait_for 'Log in' 90 welcome &&
  tap 'Log in' welcome &&
  wait_for 'nadia.jpg' 30 feed
} || status=1

adb exec-out screencap -p > smoke/screen.png || true
adb logcat -d > smoke/logcat.txt || true
if grep -E "FATAL EXCEPTION|ReactNativeJS.*(Error|Exception)" smoke/logcat.txt | grep -v "^--" | head -20; then
  echo "::error::errors in logcat (see smoke/logcat.txt)"
  status=1
fi
exit $status
