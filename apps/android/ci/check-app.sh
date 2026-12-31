#!/usr/bin/env bash
# Checks the APK that players install by hand (story 10.3): its identifier,
# its version, Android 11, arm64 alone, 16 KB pages, its two
# permissions, no backup, and the signature that lets it install over the one before.
# Usage: check-app.sh <apk> <readelf> <build-tools folder> <version code> [release],
# where release is the application to publish, not signed yet (story 10.7).
set -euo pipefail

apk="$1" readelf="$2" tools="$3" code="$4" build="${5:-debug}"
here="$(cd "$(dirname "$0")" && pwd)"
name=app.syncsave.debug
if [ "$build" = release ]; then name=app.syncsave; fi
fail() { echo "::error::$1"; exit 1; }

badging="$("$tools/aapt2" dump badging "$apk")"
grep -E '^(package|minSdk|sdkVersion|targetSdk|native-code|uses-permission)' <<<"$badging"
grep -q "^package: name='$name' versionCode='$code'" <<<"$badging" || fail "wrong identifier or version"
grep -Eq "^(minSdkVersion|sdkVersion):'30'" <<<"$badging" || fail "Android 11 is not the minimum"
grep -q "^native-code: 'arm64-v8a'$" <<<"$badging" || fail "arm64-v8a is not the only architecture"
permissions="$(grep '^uses-permission' <<<"$badging")"
wanted="uses-permission: name='android.permission.INTERNET'
uses-permission: name='android.permission.ACCESS_NETWORK_STATE'
uses-permission: name='android.permission.RECEIVE_BOOT_COMPLETED'
uses-permission: name='android.permission.POST_NOTIFICATIONS'
uses-permission: name='android.permission.PACKAGE_USAGE_STATS'"
# Only the application that updates itself may install.
updates="uses-permission: name='android.permission.REQUEST_INSTALL_PACKAGES'
uses-permission: name='android.permission.UPDATE_PACKAGES_WITHOUT_USER_ACTION'"
if [ "$build" = release ]; then wanted="$wanted
$updates"; fi
permissions="$(LC_ALL=C sort <<<"$permissions")" wanted="$(LC_ALL=C sort <<<"$wanted")"
[ "$permissions" = "$wanted" ] || fail "unexpected permissions: $permissions"

manifest="$("$tools/aapt2" dump xmltree --file AndroidManifest.xml "$apk")"
grep -q 'allowBackup.*=false' <<<"$manifest" || fail "the backups are not refused"
grep -q 'usesCleartextTraffic.*=false' <<<"$manifest" || fail "clear traffic is not refused"
if grep -q 'networkSecurityConfig' <<<"$manifest"; then fail "the test network configuration is in the APK"; fi

if [ "$build" = release ]; then
  if grep -q '^application-debuggable' <<<"$badging"; then fail "the application to publish is a debug one"; fi
  if "$tools/apksigner" verify "$apk" >/dev/null 2>&1; then fail "already signed"; fi
  bash "$here/check-alignment.sh" "$apk" "$readelf" "$tools/zipalign" 1
  echo "- $name: version code $code, $(stat -c %s "$apk") bytes, not signed" | tee -a "${GITHUB_STEP_SUMMARY:-/dev/null}"
  exit 0
fi

signature="$("$tools/apksigner" verify --print-certs "$apk" | sed -n 's/.*certificate SHA-256 digest: //p')"
[ "$signature" = "$(cat "$here/../keys/trial-not-secret.sha256")" ] || fail "not signed by the trial key: $signature"

bash "$here/check-alignment.sh" "$apk" "$readelf" "$tools/zipalign" 1
{
  echo "- syncsave-android-debug: version code $code, $(stat -c %s "$apk") bytes, API 30 and up, arm64-v8a, 16 KB pages"
  echo "- permissions: INTERNET, ACCESS_NETWORK_STATE and RECEIVE_BOOT_COMPLETED, given without a question; the notifications and the usage access, that the player may give; signed by the public trial key"
} | tee -a "${GITHUB_STEP_SUMMARY:-/dev/null}"
