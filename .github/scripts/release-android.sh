#!/usr/bin/env bash
# Signs the Android application and adds it to the files of a release (story
# 10.7), before release-sign.sh signs them all.
#
#   .github/scripts/release-android.sh UNSIGNED FILES_DIR
#
# Environment: see packaging/android/sign.sh. While the Android key does not
# exist, says so and leaves the release as it is: the other files go on.
set -euo pipefail

apk="${1:?usage: release-android.sh UNSIGNED FILES_DIR}"
files="${2:?usage: release-android.sh UNSIGNED FILES_DIR}"
name="SyncSave-$VERSION-android.apk"
code=0
"$(dirname "$0")/../../packaging/android/sign.sh" "$apk" "$files/$name" || code=$?
case "$code" in
0) ;;
3) exit 0 ;;
*) exit 1 ;;
esac
printf 'android android-arm64 %s %s %s\n' "$name" "$(stat -c %s "$files/$name")" "$(sha256sum "$files/$name" | cut -d ' ' -f 1)" >>"$files/files.txt"
