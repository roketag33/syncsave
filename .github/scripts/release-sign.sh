#!/usr/bin/env bash
# Signs a release (story 4.8): the only script that ever holds the private
# distribution key. Run by the job sign of release.yml, whose environment
# "release" opens after an approval; everything before and after works on
# public files.
#
#   .github/scripts/release-sign.sh FILES_DIR OUT
#
#   DISTRIBUTION_SIGNING_KEY   the key, PKCS#8 PEM as release-tool keygen
#                              writes it; given to this step alone
#   VERSION                    X.Y.Z
#   RELEASE_TOOL               release-tool built from this checkout
#
# FILES_DIR holds the files and files.txt, the list written by
# packaging/release-files.sh (KIND TARGET NAME SIZE SHA256). OUT, absent or
# empty, receives a copy of the files and manifest.json.
#
# The key goes from the environment to a file only its owner reads, removed
# as soon as the release is signed, and after a failure too. It is never an
# argument nor a line of the log (E04-REQ-151). release-tool refuses a key of
# the catalogue (E04-REQ-29). The signature is then checked with the keys the
# repository lists: another key signs nothing that goes further (E04-REQ-144).
set -euo pipefail
umask 077

fail() { echo "::error::$*"; exit 1; }
[ "$#" -eq 2 ] || fail "usage: release-sign.sh FILES_DIR OUT"
files="$1"
out="$2"
key="${DISTRIBUTION_SIGNING_KEY:-}"
unset DISTRIBUTION_SIGNING_KEY
[ -n "$key" ] || fail "DISTRIBUTION_SIGNING_KEY is empty: set it in the environment release (deploy/roketlab/README.md)"

list=()
while read -r kind target name size sum; do
  if [ "$(stat -c %s "$files/$name")" != "$size" ] || [ "$(sha256sum "$files/$name" | cut -d ' ' -f 1)" != "$sum" ]; then
    fail "$name is not the file of files.txt"
  fi
  list+=(--file "$kind:$target:$files/$name")
done <"$files/files.txt"
[ "${#list[@]}" -gt 0 ] || fail "files.txt names no file"

private="$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/sign.XXXXXX")"
trap 'rm -rf "$private"' EXIT
printf '%s\n' "$key" >"$private/key.pem"
key=''
"$RELEASE_TOOL" sign --key "$private/key.pem" --version "$VERSION" --out "$out" "${list[@]}" ||
  fail "the release was not signed"
rm -rf "$private"

if ! "$RELEASE_TOOL" verify --dir "$out" >/dev/null; then
  rm -rf "$out"
  fail "packaging/keys/distribution.json does not list the public key of this signature"
fi
# Public files from here on: the container of roketlab reads them.
chmod -R u=rwX,go=rX "$out"
echo "version $VERSION is signed"
