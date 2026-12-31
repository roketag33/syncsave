#!/usr/bin/env bash
# Creates the Android signing key of SyncSave, once for all (story 10.7).
# Run by the owner of the project, in Git Bash, from the repository:
#
#   bash packaging/android/create-key.sh FOLDER
#
# FOLDER, outside of any repository, receives the key, its password and
# nothing else. Keep a copy of it away from this computer: Android only
# updates an application with the key that signed it. Lost, every player has
# to install SyncSave again; stolen, someone else can sign as SyncSave.
#
# The script then asks before it gives both to the environment "release" of
# GitHub, and writes the public fingerprint in the repository, to commit.
#   --no-github   leaves GitHub alone (tests of the ci).
#   ANDROID_CERT_FILE   where the fingerprint goes (tests of the ci).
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
cert="${ANDROID_CERT_FILE:-$root/packaging/keys/android.sha256}"
repo=roketag33/syncsave

[ ! -e "$cert" ] || fail "the repository already names an Android key ($cert): a second one would cut every player off from the updates"
[ ! -e "$1" ] || fail "$1 already exists"
mkdir -p "$1"
out="$(cd "$1" && pwd)"
if git -C "$out" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  rmdir "$out"
  fail "$1 is inside a Git repository: choose a folder outside"
fi

# Git Bash would turn a subject that starts with a slash into a path.
export MSYS2_ARG_CONV_EXCL="/CN="
ANDROID_SIGNING_PASSWORD="$(openssl rand -hex 24)"
export ANDROID_SIGNING_PASSWORD
printf '%s\n' "$ANDROID_SIGNING_PASSWORD" >"$out/password.txt"
openssl req -x509 -newkey rsa:4096 -sha256 -days 36500 -subj "/CN=SyncSave" \
  -keyout "$out/key.pem" -passout env:ANDROID_SIGNING_PASSWORD -out "$out/certificate.pem" 2>/dev/null
openssl pkcs12 -export -name syncsave -inkey "$out/key.pem" -in "$out/certificate.pem" \
  -passin env:ANDROID_SIGNING_PASSWORD -passout env:ANDROID_SIGNING_PASSWORD -out "$out/syncsave-android.p12"
openssl x509 -in "$out/certificate.pem" -outform DER | openssl dgst -sha256 -r | cut -d ' ' -f 1 >"$cert"
rm "$out/key.pem" "$out/certificate.pem"
echo "The key and its password are in $out"
echo "The public fingerprint is in $cert: $(cat "$cert")"

if [ "$github" = yes ]; then
  read -r -p "Give them to the environment \"release\" of $repo on GitHub now? [y/N] " answer
  if [ "$answer" = y ] || [ "$answer" = Y ]; then
    base64 <"$out/syncsave-android.p12" | tr -d '\r\n' | gh secret set ANDROID_SIGNING_KEY --env release -R "$repo"
    printf '%s' "$ANDROID_SIGNING_PASSWORD" | gh secret set ANDROID_SIGNING_PASSWORD --env release -R "$repo"
  else
    echo "Later: set ANDROID_SIGNING_KEY (syncsave-android.p12 in base64) and ANDROID_SIGNING_PASSWORD (password.txt) there."
  fi
fi
echo "Left to do: keep a copy of $out elsewhere, then commit packaging/keys/android.sha256."
