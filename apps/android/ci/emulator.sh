#!/usr/bin/env bash
# Plays the trial of story 10.1 on the running emulator: the folders are
# authorised in one process, used in another, then after a restart of the
# device. Usage: emulator.sh <folder of the APKs>.
set -euo pipefail

apks="$1"
summary="${GITHUB_STEP_SUMMARY:-/dev/stdout}"
runner=app.syncsave.trial.test/androidx.test.runner.AndroidJUnitRunner
status=0

results() {
  adb logcat -d -v raw -s SyncSaveTrial:I | grep '^API ' | sed 's/^/- /' | tee -a "$summary" || true
  adb logcat -c || true
}

play() {
  echo "::group::$1"
  adb shell am instrument -w -e class "$1" "$runner" | tee instrument.log
  echo "::endgroup::"
  results
  if ! grep -q '^OK (' instrument.log; then
    echo "::error::$1 failed"
    echo "- FAILED: $1" >>"$summary"
    status=1
    return 1
  fi
}

wait_for_device() {
  adb wait-for-device
  timeout 300 bash -c 'until [ "$(adb shell getprop sys.boot_completed 2>/dev/null | tr -d "\r")" = 1 ]; do sleep 2; done'
  # The shared storage mounts a little after the boot.
  timeout 120 bash -c 'until adb shell ls /sdcard/Android >/dev/null 2>&1; do sleep 2; done'
}

wait_for_device
adb logcat -G 8M
# A slow runner makes the launcher stop answering; its dialog would cover the
# picker.
adb shell settings put global hide_error_dialogs 1
adb shell settings put global window_animation_scale 0
adb shell settings put global transition_animation_scale 0
adb shell settings put global animator_duration_scale 0
adb shell getprop ro.build.fingerprint
echo "- page size: $(adb shell getconf PAGE_SIZE | tr -d '\r')" | tee -a "$summary"
adb shell mkdir -p /sdcard/SyncSaveTrial
adb install "$apks/providers-debug.apk"
adb install "$apks/trial-debug.apk"
adb install -t "$apks/trial-debug-androidTest.apk"

if ! play app.syncsave.trial.GrantTest; then
  # Nothing else can run without the folders: show what is on the screen.
  adb exec-out screencap -p >screen.png || true
  adb shell uiautomator dump /sdcard/window.xml >/dev/null && adb shell cat /sdcard/window.xml || true
  exit 1
fi
play app.syncsave.trial.FilesTest || true
play app.syncsave.trial.QuirksTest || true
play app.syncsave.trial.ConformTest || true

adb reboot
sleep 10
wait_for_device
adb shell input keyevent KEYCODE_WAKEUP
adb shell wm dismiss-keyguard || true
play app.syncsave.trial.AfterRebootTest || true
exit "$status"
