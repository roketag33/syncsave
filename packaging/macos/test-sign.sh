#!/usr/bin/env bash
# Tests create-key.sh and sign.sh with throwaway keys, on the disk image of
# build.sh. Run by the ci on macOS: no key of it leaves the job.
#
#   VERSION=X.Y.Z packaging/macos/test-sign.sh ADHOC.dmg
set -euo pipefail

image="$(cd "$(dirname "${1:?usage: test-sign.sh ADHOC.dmg}")" && pwd)/$(basename "$1")"
cd "$(dirname "$0")/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
export VERSION MACOS_CERT_FILE="$work/cert"

make_key() { MACOS_CERT_FILE="$2" bash packaging/macos/create-key.sh --no-github "$work/$1" >/dev/null; }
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
key() { base64 <"$work/$1/syncsave-macos.p12" | tr -d '\n'; }
sign() { MACOS_SIGNING_KEY="$1" MACOS_SIGNING_PASSWORD="$2" packaging/macos/sign.sh "$image" "$work/out.dmg"; }

keychains="$(security list-keychains -d user)"
expect 3 "keeps its ad hoc signature" sign "" ""
make_key good "$work/cert"
make_key other "$work/other-cert"
expect 1 "already names a Mac key" bash packaging/macos/create-key.sh --no-github "$work/again"
good="$(key good)" password="$(cat "$work/good/password.txt")"
expect 1 "MACOS_SIGNING_PASSWORD is empty" sign "$good" ""
expect 1 "MACOS_SIGNING_KEY is empty" sign "" "$password"
expect 1 "was not signed" sign "$good" "wrong"
expect 1 "does not name" sign "$(key other)" "$(cat "$work/other/password.txt")"
VERSION=99.0.0 expect 1 "is not app.syncsave.desktop" sign "$good" "$password"
mv "$work/cert" "$work/kept"
expect 3 "keeps its ad hoc signature" sign "$good" "$password"
mv "$work/kept" "$work/cert"
[ ! -e "$work/out.dmg" ] || { echo "a refused application was written"; exit 1; }
expect 0 "is signed by" sign "$good" "$password"
[ "$keychains" = "$(security list-keychains -d user)" ] || { echo "the keychains of the machine changed"; exit 1; }
if security find-certificate -c SyncSave >/dev/null 2>&1; then echo "the certificate is left"; exit 1; fi
echo "ok: nothing of the key is left"
