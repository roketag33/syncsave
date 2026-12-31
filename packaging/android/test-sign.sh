#!/usr/bin/env bash
# Tests create-key.sh, sign.sh and release-android.sh with throwaway keys
# (story 10.7), on the APK of build.sh. Run by the ci: no key of it leaves
# the job.
#
#   VERSION=X.Y.Z packaging/android/test-sign.sh UNSIGNED.apk
set -euo pipefail

apk="$(realpath "${1:?usage: test-sign.sh UNSIGNED.apk}")"
cd "$(dirname "$0")/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
export VERSION ANDROID_CERT_FILE="$work/cert"

make_key() { ANDROID_CERT_FILE="$2" bash packaging/android/create-key.sh --no-github "$work/$1" >/dev/null; }
# expect CODE TEXT COMMAND...: the exit code, and what is said.
expect() {
  local code="$1" text="$2" got=0
  shift 2
  "$@" >"$work/log" 2>&1 || got=$?
  if [ "$got" -ne "$code" ] || ! grep -q -- "$text" "$work/log"; then
    cat "$work/log"
    echo "exit $got, want $code with: $text"
    exit 1
  fi
  echo "ok: $(tail -n 1 "$work/log" | sed 's/^::[a-z]*:://')"
}
key() { base64 -w 0 "$work/$1/syncsave-android.p12"; }
sign() { ANDROID_SIGNING_KEY="$1" ANDROID_SIGNING_PASSWORD="$2" packaging/android/sign.sh "${3:-$apk}" "$work/out.apk"; }

expect 3 "without Android" sign "" ""
make_key good "$work/cert"
make_key other "$work/other-cert"
expect 1 "already names an Android key" bash packaging/android/create-key.sh --no-github "$work/again"
good="$(key good)" password="$(cat "$work/good/password.txt")"
expect 1 "ANDROID_SIGNING_PASSWORD is empty" sign "$good" ""
expect 1 "ANDROID_SIGNING_KEY is empty" sign "" "$password"
expect 1 "was not signed" sign "$good" "wrong"
expect 1 "does not name" sign "$(key other)" "$(cat "$work/other/password.txt")"
VERSION=99.0.0 expect 1 "is not app.syncsave" sign "$good" "$password"
mv "$work/cert" "$work/kept"
expect 3 "without Android" sign "$good" "$password"
mv "$work/kept" "$work/cert"
[ ! -e "$work/out.apk" ] || { echo "a refused APK was written"; exit 1; }
expect 0 "is signed by" sign "$good" "$password"
first="$(sha256sum <"$work/out.apk")"
# The same APK again: a publication cut short is taken up (E04-REQ-150).
expect 0 "is signed by" sign "$good" "$password"
[ "$first" = "$(sha256sum <"$work/out.apk")" ] || { echo "two signatures of one APK differ"; exit 1; }

# The list of the files of the release.
mkdir "$work/files"
echo "daemon linux-amd64 syncsave 1 $(printf '%064d' 0)" >"$work/files/files.txt"
cp "$work/files/files.txt" "$work/five"
ANDROID_SIGNING_KEY="" ANDROID_SIGNING_PASSWORD="" expect 0 "without Android" .github/scripts/release-android.sh "$apk" "$work/files"
cmp "$work/five" "$work/files/files.txt"
ANDROID_SIGNING_KEY="$good" ANDROID_SIGNING_PASSWORD="wrong" expect 1 "was not signed" .github/scripts/release-android.sh "$apk" "$work/files"
cmp "$work/five" "$work/files/files.txt"
ANDROID_SIGNING_KEY="$good" ANDROID_SIGNING_PASSWORD="$password" expect 0 "is signed by" .github/scripts/release-android.sh "$apk" "$work/files"
name="SyncSave-$VERSION-android.apk"
[ "$(tail -n 1 "$work/files/files.txt")" = "android android-arm64 $name $(stat -c %s "$work/files/$name") ${first%% *}" ] ||
  { cat "$work/files/files.txt"; exit 1; }
echo "ok: $name joins the files of the release"
