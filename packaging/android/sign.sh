#!/usr/bin/env bash
# Signs the APK of a version with the Android key, then checks it (story
# 10.7). The only script that ever holds this key, in the job sign of
# release.yml.
#
#   packaging/android/sign.sh UNSIGNED OUT
#
#   ANDROID_SIGNING_KEY        the PKCS#12 file of create-key.sh, in base64
#   ANDROID_SIGNING_PASSWORD   its password
#   VERSION                    X.Y.Z, which the APK must carry
#   ANDROID_CERT_FILE          SHA-256 of the certificate the players have
#                              (default packaging/keys/android.sha256)
#   ANDROID_HOME               its newest build tools are used
#
# Exits with 3, and signs nothing, while the key does not exist: neither
# secret, or no fingerprint in the repository. Anything half done, another
# key, or another APK is a failure (1).
set -euo pipefail
umask 077

fail() { echo "::error::$*"; exit 1; }
absent() { echo "::warning::$*: this version is published without Android (packaging/android/create-key.sh, deploy/roketlab/README.md)"; exit 3; }
[ "$#" -eq 2 ] || fail "usage: sign.sh UNSIGNED OUT"
root="$(cd "$(dirname "$0")/../.." && pwd)"
cert="${ANDROID_CERT_FILE:-$root/packaging/keys/android.sha256}"
key="${ANDROID_SIGNING_KEY:-}"
unset ANDROID_SIGNING_KEY
password="${ANDROID_SIGNING_PASSWORD:-}"
unset ANDROID_SIGNING_PASSWORD

if [ -z "$key" ] && [ -z "$password" ]; then absent "ANDROID_SIGNING_KEY and ANDROID_SIGNING_PASSWORD are not set in the environment release"; fi
[ -n "$key" ] || fail "ANDROID_SIGNING_KEY is empty, ANDROID_SIGNING_PASSWORD is not"
[ -n "$password" ] || fail "ANDROID_SIGNING_PASSWORD is empty, ANDROID_SIGNING_KEY is not"
[ -s "$cert" ] || absent "packaging/keys/android.sha256 does not name the certificate of the Android key"

tools="$(find "${ANDROID_HOME:?}/build-tools" -mindepth 1 -maxdepth 1 -type d | sort -V | tail -n 1)"
badging="$("$tools/aapt2" dump badging "$1")" || fail "the APK cannot be read"
name="$(sed -n '1p' <<<"$badging")"
case "$name" in
*"package: name='app.syncsave' "*" versionName='$VERSION' "*) ;;
*) fail "the APK is not app.syncsave $VERSION" ;;
esac
if grep -q "^application-debuggable" <<<"$badging"; then fail "the APK is a debug one"; fi

private="$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/android.XXXXXX")"
trap 'rm -rf "$private"' EXIT
base64 --decode <<<"$key" >"$private/key.p12" 2>/dev/null || fail "ANDROID_SIGNING_KEY is not base64"
key=''
# The APK built by Gradle is aligned already; its alignment is kept.
KEY_PASSWORD="$password" "$tools/apksigner" sign --ks "$private/key.p12" --ks-type PKCS12 --ks-pass env:KEY_PASSWORD \
  --v4-signing-enabled false --alignment-preserved true --out "$private/signed.apk" "$1" || fail "the APK was not signed"
rm "$private/key.p12"
password=''

signer="$("$tools/apksigner" verify --min-sdk-version 30 --print-certs "$private/signed.apk" | sed -n 's/.*certificate SHA-256 digest: //p')" ||
  fail "the signature does not check"
[ "$signer" = "$(tr -d '[:space:]' <"$cert")" ] ||
  fail "signed by $signer, which packaging/keys/android.sha256 does not name: no player could install this update"
"$tools/zipalign" -c -P 16 4 "$private/signed.apk" >/dev/null || fail "the APK is not aligned"
install -m 0644 "$private/signed.apk" "$2"
echo "the APK of version $VERSION is signed by $signer"
