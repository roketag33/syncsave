#!/usr/bin/env bash
# Plays the application of story 10.3 on the running emulator, against the
# real Service on this host (internal/e2e/harness_test.go).
# Usage: app.sh <folder of the APKs and of the test Service> [<tests>], where
# another list of tests than the whole one only serves to work on them.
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
  if ! grep -q '^OK (' instrument.log; then
    adb logcat -d -b crash | tail -40 || true
    adb logcat -d -b events | grep -E "am_(kill|crash|proc_died).*$package" | tail -8 || true
  fi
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
(cd "$root/internal/e2e" && SYNCSAVE_HARNESS=1 SYNCSAVE_HARNESS_APKS="$apks" exec "$apks/harness" -test.run '^TestHarness$' -test.timeout 85m -test.v) >harness.log 2>&1 &
trap 'curl -s http://127.0.0.1:8090/quit || true; wait || true' EXIT
timeout 180 bash -c 'until curl -sf http://127.0.0.1:8090/devices >/dev/null; do sleep 1; done' || { cat harness.log; exit 1; }

wait_for_device
adb logcat -G 8M
adb shell settings put global hide_error_dialogs 1
# "Viewing full screen", which Android puts over a game the first time.
adb shell settings put secure immersive_mode_confirmations confirmed
for scale in window_animation_scale transition_animation_scale animator_duration_scale; do
  adb shell settings put global $scale 0
done
adb shell mkdir -p /sdcard/SyncSaveScreens
adb install "$apks/app-e2e.apk"
adb install -t "$apks/app-e2e-androidTest.apk"

# The emulators that players have (real-emulators.sh), and the core of the
# trials, for MelonTest and RetroArchTest.
for apk in "$root"/real/*.apk; do
  if [ -e "$apk" ]; then adb push "$apk" "/data/local/tmp/real-$(basename "$apk")" >/dev/null; fi
done
adb push "$apks/trial_core.so" /data/local/tmp/ >/dev/null

# The tests install and remove these ones themselves (story 10.4).
for apk in "$apks"/emulators-*-debug.apk; do adb push "$apk" /data/local/tmp/ >/dev/null; done
for tree in melonds-saves melonds-empty-saves melonds-apart-saves melonds-apart-games retroarch-saves retroarch-games; do
  curl -sf "http://127.0.0.1:8090/tree?case=${tree%-*}&role=${tree##*-}" -o tree.zip
  python3 -m zipfile -e tree.zip "trees/$tree"
done
adb push trees /data/local/tmp/ >/dev/null

# FoldersTest leaves the console linked, for what follows.
all="ClosureTest OpenTest MelonTest RetroArchTest PathTest PathScreensTest ShelfTest ShelfScreensTest PlayTest BackgroundTest ScreensTest FolderScreensTest AccountTest UpdateTest FoldersTest"
control=http://127.0.0.1:8090
# Android 11 ends SyncSave when it gives this one (UpdateTest).
if [ "$(adb shell getprop ro.build.version.sdk | tr -d '\r')" = 30 ]; then
  adb shell appops set $package REQUEST_INSTALL_PACKAGES allow
fi
for test in ${2:-$all}; do play "$test"; done
adb pull /sdcard/SyncSaveScreens/. screens/ >/dev/null || failed "no picture"

encoded() { python3 -c 'import sys, urllib.parse; print(urllib.parse.quote(sys.argv[1]))' "$1"; }
plays_alone() {
  if [ -n "$(adb shell pidof $package | tr -d '\r')" ]; then failed "$1: SyncSave still runs"; fi
  curl -sf "$control/progress?case=melonds&words=$(encoded "$1")" -o progress.sav
  adb push progress.sav "/sdcard/Roms/nds/Comet Quest.sav" >/dev/null
  adb shell cmd jobscheduler run -f $package 1
  for _ in $(seq 60); do
    if [ "$(curl -s "$control/played")" = "$1" ]; then
      if adb shell dumpsys activity activities | grep -q "ResumedActivity.*$package/"; then failed "$1: the interface opened"; fi
      echo "- $1: sent by the job, SyncSave never opened" | tee -a "$summary"
      return
    fi
    sleep 1
  done
  adb shell dumpsys jobscheduler $package | head -80 || true
  failed "$1: not sent"
}

# Story 10.7: the test application really goes from a version to the next one,
# then to another one, as a player does it. Android ends the application, and
# with it any instrumented test: this host presses the buttons.
installed() { adb shell dumpsys package $package | sed -n 's/^ *versionName=//p' | tr -d '\r' | head -1; }
# What a screen that does not come waits for: the threads of SyncSave, the
# activity, and the end of the journal.
stuck() {
  local pid
  adb shell dumpsys activity activities | grep -E "ResumedActivity|mLastPausedActivity|state=" | head -8 || true
  pid="$(adb shell pidof $package | tr -d '\r')"
  echo "process: ${pid:-none}"
  adb logcat -d | grep -vE " (chatty|EGL_emulation|HostConnection): " | tail -60 | cut -c1-220 || true
  [ -n "$pid" ] || return 0
  adb root >/dev/null 2>&1 || true
  adb wait-for-device
  adb shell "rm -f /data/anr/*; kill -3 $pid; sleep 3; cat /data/anr/*" | grep -vE '^  \| |^$' | head -260 || true
}
tap() { python3 "$root/apps/android/ci/tap.py" "$@" || { adb exec-out screencap -p >"screens/failed-tap.png"; stuck; failed "no button $1"; return 1; }; }
becomes() {
  for _ in $(seq 90); do
    if [ "$(installed)" = "$1-e2e" ]; then return; fi
    sleep 1
  done
  adb exec-out screencap -p >"screens/failed-update-$1.png" || true
  failed "still version $(installed), not $1"
  return 1
}
# The regular job of the saves, while SyncSave shows nothing.
job_state() { adb shell cmd jobscheduler get-job-state $package 1 | tr -d '\r' | head -1; }
jobs_left() {
  local state
  state="$(job_state || true)"
  [[ "$state" == *waiting* || "$state" == *pending* || "$state" == *active* || "$state" == *ready* ]]
}
planned() {
  for _ in $(seq 30); do
    if jobs_left; then
      if adb shell dumpsys activity activities | grep -q "ResumedActivity.*$package/"; then failed "$1: the interface opened"; fi
      echo "- $1: the saves are planned ($(job_state || true)), SyncSave never opened" | tee -a "$summary"
      return
    fi
    sleep 1
  done
  job_state || true
  adb shell dumpsys jobscheduler | grep -A12 "JOB #.*$package" | head -40 || true
  failed "$1: nothing is planned"
}
updates_itself() {
  local api
  api="$(adb shell getprop ro.build.version.sdk | tr -d '\r')"
  # Linked, with a folder and settings of its own; version 0.1.1 is found.
  play BeforeUpdateTest
  adb shell am force-stop $package
  adb shell appops set $package REQUEST_INSTALL_PACKAGES default
  adb shell am start -W -n $package/app.syncsave.android.MainActivity
  tap "Player 1" || return 0
  tap "Update" || return 0
  tap "Continue" || return 0
  sleep 3
  adb exec-out screencap -p >screens/update-permission.png
  tap "Allow from this source" || return 0
  sleep 1
  adb shell input keyevent KEYCODE_BACK
  if [ "$api" -lt 31 ]; then
    tap "Update|Install" com.android.packageinstaller com.google.android.packageinstaller || return 0
  fi
  becomes 0.1.1 || return 0
  echo "- API $api: updated from a press on Update to $(installed)$([ "$api" -lt 31 ] && echo ", confirmed once to Android" || echo ", without a question")" | tee -a "$summary"
  # Android itself refuses the key of someone else, whoever asks.
  if adb install -r "$apks/other-key.apk"; then failed "an APK of another key was installed"; fi
  planned "after the update"
  # Android ends a process at rest only: the one that planned just worked.
  for _ in $(seq 30); do
    adb shell am kill $package
    if [ -z "$(adb shell pidof $package | tr -d '\r')" ]; then break; fi
    sleep 1
  done
  plays_alone "played after the update"
  # Whatever Android keeps of the jobs, SyncSave plans them again itself.
  adb shell cmd jobscheduler cancel $package || true
  echo "after the cancellation: $(job_state || true)"
  if jobs_left; then failed "the jobs were not cancelled"; fi
  adb install -r "$apks/version-0.1.1.apk"
  planned "after a replacement that lost the jobs"
  play AfterUpdateTest

  # The next one comes alone, while nobody uses the console; never while the
  # screen is on, for a game may run.
  curl -sf "$control/publish?version=0.1.2&apk=version-0.1.2.apk"
  adb shell input keyevent KEYCODE_HOME
  sleep 2
  adb shell cmd jobscheduler run -f $package 4
  sleep 20
  [ "$(installed)" = 0.1.1-e2e ] || failed "updated while the screen is on"
  adb shell input keyevent KEYCODE_SLEEP
  sleep 3
  adb shell cmd jobscheduler run -f $package 4
  if [ "$api" -ge 31 ]; then
    becomes 0.1.2 || true
    echo "- API $api: updated alone to $(installed), the screen off, without a question" | tee -a "$summary"
  else
    sleep 20
    [ "$(installed)" = 0.1.1-e2e ] || failed "updated without the player"
    echo "- API $api: found alone, not installed: Android asks first" | tee -a "$summary"
  fi
  adb shell input keyevent KEYCODE_WAKEUP
  adb shell wm dismiss-keyguard || true
  sleep 3
  play AfterUpdateTest
}

if [ "${2:-$all}" != "$all" ]; then
  if grep -q UpdateTest <<<"$2"; then updates_itself; fi
  adb pull /sdcard/SyncSaveScreens/. screens/ >/dev/null || true
  echo "- INCOMPLETE: only $2" | tee -a "$summary"
  exit "$status"
fi

# E10-REQ-12: another process, then another start of the system.
adb shell am force-stop $package
play AfterKillTest

# Story 10.5: a game played while SyncSave has no process leaves by the job of
# Android, before and after another start of the system, never opened.
curl -sf "$control/play?case=melonds&words=$(encoded "comet at level 3")"
adb shell am start -W -n $package/app.syncsave.android.MainActivity
tap "Player 1" || true
sleep 8
adb shell input keyevent KEYCODE_HOME
sleep 5
adb shell am kill $package
sleep 2
plays_alone "played after the end of the process"

adb reboot
sleep 10
wait_for_device
adb shell input keyevent KEYCODE_WAKEUP
adb shell wm dismiss-keyguard || true
sleep 20
adb shell am kill $package
sleep 2
plays_alone "played after a start of the system"
play AfterKillTest

updates_itself
adb pull /sdcard/SyncSaveScreens/. screens/ >/dev/null || true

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
# Nor the name of a game of the player: no test looks for this one. Android
# itself writes the files any application opens or no longer finds (MediaProvider,
# ExternalStorage), and a test that fails writes what it saw (TestRunner).
if grep "Deep Cave" logcat.txt | grep -vE ' (MediaProvider|ExternalStorage|TestRunner): '; then
  failed "the name of a game is in the journal"
fi

# The APK of the players installs, then installs over itself. It cannot open
# here: the arm64 translation of the emulator announces HWCAP_CPUID but not
# the register the Go runtime then reads (MIDR_EL1). The job arm64 runs the
# Core on a real arm64 processor instead.
if adb install "$apks/app-debug.apk" && adb install -r "$apks/app-debug.apk"; then
  echo "- the arm64 APK installs, and installs again over itself" | tee -a "$summary"
else
  failed "the arm64 APK does not install"
fi
exit "$status"
