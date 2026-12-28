#!/usr/bin/env bash
# Plays the application of story 10.3 on the running emulator, against the
# real Service on this host (internal/e2e/harness_test.go).
# Usage: app.sh <folder of the APKs and of the test Service>.
set -euo pipefail

apks="$(cd "$1" && pwd)"
root="$PWD"
summary="${GITHUB_STEP_SUMMARY:-/dev/stdout}"
package=app.syncsave.e2e
runner=$package.test/androidx.test.runner.AndroidJUnitRunner
status=0

failed() {
  echo "::error::$1"
  echo "- FAILED: $1" >>"$summary"
  status=1
}

play() {
  echo "::group::$1"
  adb shell am instrument -w -e class "app.syncsave.android.$1" "$runner" | tee instrument.log
  echo "::endgroup::"
  adb logcat -d >>logcat.txt || true
  adb logcat -d -v raw -s SyncSaveTrial:I | grep '^API ' | sed 's/^/- /' | tee -a "$summary" || true
  adb logcat -c || true
  if ! grep -q '^OK (' instrument.log; then
    adb exec-out screencap -p >"screens/failed-$1.png" || true
    failed "$1"
  fi
}

wait_for_device() {
  adb wait-for-device
  timeout 300 bash -c 'until [ "$(adb shell getprop sys.boot_completed 2>/dev/null | tr -d "\r")" = 1 ]; do sleep 2; done'
  timeout 120 bash -c 'until adb shell ls /sdcard/Android >/dev/null 2>&1; do sleep 2; done'
  # The loopback address of the emulator leads to the one of this host.
  adb reverse tcp:8080 tcp:8080
  adb reverse tcp:8090 tcp:8090
}

mkdir -p screens
(cd "$root/internal/e2e" && SYNCSAVE_HARNESS=1 exec "$apks/harness" -test.run '^TestHarness$' -test.timeout 55m -test.v) >harness.log 2>&1 &
trap 'curl -s http://127.0.0.1:8090/quit || true; wait || true' EXIT
timeout 180 bash -c 'until curl -sf http://127.0.0.1:8090/devices >/dev/null; do sleep 1; done' || { cat harness.log; exit 1; }

wait_for_device
adb logcat -G 8M
adb shell settings put global hide_error_dialogs 1
for scale in window_animation_scale transition_animation_scale animator_duration_scale; do
  adb shell settings put global $scale 0
done
adb shell mkdir -p /sdcard/SyncSaveScreens
adb install "$apks/app-e2e.apk"
adb install -t "$apks/app-e2e-androidTest.apk"

play ScreensTest
adb pull /sdcard/SyncSaveScreens/. screens/ >/dev/null || failed "no picture"
play AccountTest

# E10-REQ-12: another process, then another start of the system.
adb shell am force-stop $package
play AfterKillTest
adb reboot
sleep 10
wait_for_device
adb shell input keyevent KEYCODE_WAKEUP
adb shell wm dismiss-keyguard || true
play AfterKillTest

# E10-REQ-01: the application listens on no port.
adb shell am start -W -n $package/app.syncsave.android.MainActivity
sleep 5
uid="$(adb shell pm list packages -U $package | tr -d '\r' | grep "^package:$package " | sed 's/.*uid://')"
[ -n "$(adb shell pidof $package)" ] || failed "the application does not stay open"
listening="$(adb shell cat /proc/net/tcp /proc/net/tcp6 | awk -v uid="$uid" '$4 == "0A" && $8 == uid')"
if [ -z "$uid" ] || [ -n "$listening" ]; then failed "the application (uid $uid) listens: $listening"; fi

# E10-REQ-13: nothing enters a backup, and the state is private.
adb shell bmgr enable true >/dev/null || true
backup="$(adb shell bmgr backupnow $package 2>&1 | tr -d '\r')"
echo "$backup"
grep -qi "not allowed" <<<"$backup" || failed "the backup of Android was not refused"
if adb shell cat "/data/user/0/$package/no_backup/state/state.json" 2>/dev/null | grep -q .; then failed "the state is readable"; fi

# No secret in the journal.
adb logcat -d >>logcat.txt || true
curl -sf http://127.0.0.1:8090/tokens >secrets.txt
[ "$(wc -l <secrets.txt)" -ge 5 ] || failed "the test Service saw too few tokens"
if grep -qFf secrets.txt logcat.txt; then failed "a device token or a pairing code is in the journal"; fi
rm -f secrets.txt

# The APK of the players, where the emulator translates arm64: it opens.
if adb install "$apks/app-debug.apk"; then
  adb shell am start -W -n app.syncsave.debug/app.syncsave.android.MainActivity
  sleep 15
  adb exec-out screencap -p >screens/arm64-debug.png || true
  if [ -n "$(adb shell pidof app.syncsave.debug)" ]; then
    echo "- the arm64 APK opens on this emulator" | tee -a "$summary"
  else
    adb logcat -d -b crash | tail -40
    echo "- the arm64 APK does not stay open on this emulator (translated arm64)" | tee -a "$summary"
  fi
else
  echo "- this emulator does not run arm64: the APK of the players was not opened" | tee -a "$summary"
fi
exit "$status"
