#!/usr/bin/env bash
# Signs the application of a disk image with the key of create-key.sh, puts it
# in a new disk image, then checks it. The only script that ever holds this key,
# in the job macos of release.yml. macOS only; needs dmgbuild (setup.sh image).
#
#   packaging/macos/sign.sh ADHOC.dmg OUT.dmg
#
#   MACOS_SIGNING_KEY        the PKCS#12 file of create-key.sh, in base64
#   MACOS_SIGNING_PASSWORD   its password
#   VERSION                  X.Y.Z, which the application must carry
#   MACOS_CERT_FILE          SHA-256 of the certificate the players have
#                            (default packaging/keys/macos.sha256)
#
# Exits with 3, and signs nothing, while the key does not exist: neither
# secret, or no fingerprint in the repository. Anything half done, another key,
# or another application is a failure (1).
set -euo pipefail
umask 022

fail() { echo "::error::$*"; exit 1; }
absent() { echo "::warning::$*: the application for Mac keeps its ad hoc signature (packaging/macos/create-key.sh, deploy/roketlab/README.md)"; exit 3; }
[ "$#" -eq 2 ] || fail "usage: sign.sh ADHOC.dmg OUT.dmg"
root="$(cd "$(dirname "$0")/../.." && pwd)"
cert="${MACOS_CERT_FILE:-$root/packaging/keys/macos.sha256}"
key="${MACOS_SIGNING_KEY:-}"
unset MACOS_SIGNING_KEY
password="${MACOS_SIGNING_PASSWORD:-}"
unset MACOS_SIGNING_PASSWORD

if [ -z "$key" ] && [ -z "$password" ]; then absent "MACOS_SIGNING_KEY and MACOS_SIGNING_PASSWORD are not set in the environment release"; fi
[ -n "$key" ] || fail "MACOS_SIGNING_KEY is empty, MACOS_SIGNING_PASSWORD is not"
[ -n "$password" ] || fail "MACOS_SIGNING_PASSWORD is empty, MACOS_SIGNING_KEY is not"
[ -s "$cert" ] || absent "packaging/keys/macos.sha256 does not name the certificate of the Mac key"

private="$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/macos.XXXXXX")"
chmod 700 "$private"
keychain="$private/signing.keychain-db"
mount="$private/image"
before=()
while IFS= read -r line; do
  line="${line#*\"}"
  before+=("${line%\"*}")
done < <(security list-keychains -d user)
trusted=no
clean() {
  [ "$trusted" = no ] || sudo security remove-trusted-cert -d "$private/certificate.pem" >/dev/null 2>&1 || true
  security list-keychains -d user -s ${before[@]+"${before[@]}"} >/dev/null 2>&1 || true
  security delete-keychain "$keychain" >/dev/null 2>&1 || true
  hdiutil detach -quiet -force "$mount" >/dev/null 2>&1 || true
  rm -rf "$private"
}
trap clean EXIT

app="$private/SyncSave.app"
hdiutil attach -quiet -nobrowse -readonly -mountpoint "$mount" "$1" || fail "the disk image cannot be opened"
ditto "$mount/SyncSave.app" "$app" || fail "the disk image has no application"
hdiutil detach -quiet "$mount"
value() { plutil -extract "$1" raw "$app/Contents/Info.plist"; }
if [ "$(value CFBundleIdentifier)" != app.syncsave.desktop ] || [ "$(value CFBundleShortVersionString)" != "$VERSION" ]; then
  fail "the application is not app.syncsave.desktop $VERSION"
fi
codesign --verify --deep --strict "$app" || fail "the application was changed since the ci"

(umask 077 && base64 -D >"$private/key.p12" 2>/dev/null <<<"$key") || fail "MACOS_SIGNING_KEY is not base64"
key=''
# The password of a keychain thrown away at the end.
lock="$(openssl rand -hex 24)"
security create-keychain -p "$lock" "$keychain"
security set-keychain-settings "$keychain"
security unlock-keychain -p "$lock" "$keychain"
security import "$private/key.p12" -k "$keychain" -f pkcs12 -P "$password" -T /usr/bin/codesign >/dev/null 2>&1 ||
  fail "the key cannot be read with this password: the application was not signed"
rm "$private/key.p12"
password=''
security set-key-partition-list -S apple-tool:,apple: -s -k "$lock" "$keychain" >/dev/null
security list-keychains -d user -s "$keychain" ${before[@]+"${before[@]}"}
security find-certificate -p "$keychain" >"$private/certificate.pem"
digest() { openssl x509 -in "$private/certificate.pem" -outform DER | openssl dgst "-$1" -r | cut -d ' ' -f 1; }
wanted="$(tr -d '[:space:]' <"$cert")"
[ "$(digest sha256)" = "$wanted" ] ||
  fail "the key has the certificate $(digest sha256), which packaging/keys/macos.sha256 does not name: every Mac would ask its question again"
identity="$(digest sha1)"

# codesign only signs with a certificate this machine trusts.
if ! security find-identity -v -p codesigning "$keychain" | grep -qi "$identity"; then
  sudo -n security add-trusted-cert -d -r trustRoot -p codeSign "$private/certificate.pem" || fail "this machine does not trust the certificate"
  trusted=yes
fi

# The inside first. The Daemon gets an identifier of its own, the same in every
# version; the application keeps the one of its bundle.
options=()
if codesign -dv "$app" 2>&1 | grep -q 'flags=.*runtime'; then options=(--options runtime); fi
sign() { codesign --force --sign "$identity" --keychain "$keychain" --timestamp=none --preserve-metadata=entitlements ${options[@]+"${options[@]}"} "$@"; }
sign --identifier app.syncsave.desktop.daemon "$app/Contents/MacOS/syncsave" || fail "the Daemon was not signed"
sign --identifier app.syncsave.desktop "$app" || fail "the application was not signed"

codesign --verify --deep --strict "$app" || fail "the signature does not check"
# What macOS keeps of an access is this requirement: it must name the
# certificate and the application, never this very version.
requirement="$(codesign -d -r- "$app" 2>/dev/null)"
requirement="${requirement#*designated => }"
case "$requirement" in
*cdhash*) fail "the signature only names this version: $requirement" ;;
*'identifier "app.syncsave.desktop"'*[Hh]\"*"$identity"*) ;;
*) fail "the signature does not name the application and its certificate: $requirement" ;;
esac

image="$private/signed.dmg"
dmgbuild -s "$root/packaging/macos/dmg-settings.py" -D app="$app" -D here="$root/packaging/macos" SyncSave "$image" >/dev/null
hdiutil verify -quiet "$image"
mkdir -p "$(dirname "$2")"
install -m 0644 "$image" "$2"
echo "the application for Mac $VERSION is signed by $wanted: $requirement"
