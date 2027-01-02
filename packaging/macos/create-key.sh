#!/usr/bin/env bash
# Creates the key that signs SyncSave for Mac, once for all. Run by the owner
# of the project, in Git Bash, from the repository:
#
#   bash packaging/macos/create-key.sh FOLDER
#
# It is no account of Apple: the certificate is signed by itself. macOS still
# asks to confirm the first opening, but it knows each version for the same
# application, and keeps the access to the folders the player allowed (TN2206
# and TN3127 of Apple).
#
# FOLDER, outside of any repository, receives the key, its password and nothing
# else. Keep a copy of it away from this computer. Lost, every Mac asks its
# question once more; stolen, a program of someone else can take the access
# given to SyncSave.
#
# The script then asks before it gives both to the environment "release" of
# GitHub, and writes the public fingerprint in the repository, to commit.
#   --no-github   leaves GitHub alone (tests of the ci).
#   MACOS_CERT_FILE   where the fingerprint goes (tests of the ci).
set -euo pipefail
umask 077

fail() { echo "error: $*" >&2; exit 1; }
github=yes
if [ "${1:-}" = --no-github ]; then
  github=no
  shift
fi
[ "$#" -eq 1 ] || fail "usage: create-key.sh [--no-github] FOLDER"
root="$(cd "$(dirname "$0")/../.." && pwd)"
cert="${MACOS_CERT_FILE:-$root/packaging/keys/macos.sha256}"
repo=roketag33/syncsave

[ ! -e "$cert" ] || fail "the repository already names a Mac key ($cert): with a second one, every Mac would ask its question again"
[ ! -e "$1" ] || fail "$1 already exists"
mkdir -p "$1"
out="$(cd "$1" && pwd)"
if git -C "$out" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  rmdir "$out"
  fail "$1 is inside a Git repository: choose a folder outside"
fi

MACOS_SIGNING_PASSWORD="$(openssl rand -hex 24)"
export MACOS_SIGNING_PASSWORD
printf '%s\n' "$MACOS_SIGNING_PASSWORD" >"$out/password.txt"
# What codesign asks of a certificate.
cat >"$out/request.cnf" <<'CNF'
[req]
prompt = no
distinguished_name = name
x509_extensions = signing
[name]
CN = SyncSave
[signing]
basicConstraints = critical, CA:false
keyUsage = critical, digitalSignature
extendedKeyUsage = critical, codeSigning
CNF
openssl req -x509 -newkey rsa:4096 -sha256 -days 36500 -config "$out/request.cnf" \
  -keyout "$out/key.pem" -passout env:MACOS_SIGNING_PASSWORD -out "$out/certificate.pem" 2>/dev/null
# The keychain of macOS reads neither the ciphers nor the digest that OpenSSL 3
# takes by itself for this file.
openssl pkcs12 -export -name SyncSave -inkey "$out/key.pem" -in "$out/certificate.pem" \
  -keypbe PBE-SHA1-3DES -certpbe PBE-SHA1-3DES -macalg sha1 \
  -passin env:MACOS_SIGNING_PASSWORD -passout env:MACOS_SIGNING_PASSWORD -out "$out/syncsave-macos.p12"
openssl x509 -in "$out/certificate.pem" -outform DER | openssl dgst -sha256 -r | cut -d ' ' -f 1 >"$cert"
rm "$out/key.pem" "$out/certificate.pem" "$out/request.cnf"
echo "The key and its password are in $out"
echo "The public fingerprint is in $cert: $(cat "$cert")"

if [ "$github" = yes ]; then
  read -r -p "Give them to the environment \"release\" of $repo on GitHub now? [y/N] " answer
  if [ "$answer" = y ] || [ "$answer" = Y ]; then
    base64 <"$out/syncsave-macos.p12" | tr -d '\r\n' | gh secret set MACOS_SIGNING_KEY --env release -R "$repo"
    printf '%s' "$MACOS_SIGNING_PASSWORD" | gh secret set MACOS_SIGNING_PASSWORD --env release -R "$repo"
  else
    echo "Later: set MACOS_SIGNING_KEY (syncsave-macos.p12 in base64) and MACOS_SIGNING_PASSWORD (password.txt) there."
  fi
fi
echo "Left to do: keep a copy of $out elsewhere, then commit packaging/keys/macos.sha256."
