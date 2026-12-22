#!/usr/bin/env bash
# Test of the signature and of the placement of a release (story 4.8,
# E04-REQ-155), with throwaway keys, in the job release-scripts of ci.yml:
#
#   deploy/roketlab/release/test-release.sh WORK
#
# The signature runs as in the job sign of release.yml.
# WORK, an empty folder outside the repository, keeps for the next step:
# signed/ (a signed release), files.txt and release-tool, which trusts its
# key. The containers run with the restrictions of the one of roketlab
# (.github/scripts/portainer-run.sh).
set -euo pipefail

root="$(cd "$(dirname "$0")/../../.." && pwd)"
work="$(cd "${1:?usage: test-release.sh WORK}" && pwd)"
image=syncsave-release:ci
volume=release-ci
count=release-ci-count

step() { echo "test-release: ok: $*"; }
fail() { echo "test-release: FAIL: $*" >&2; exit 1; }

# Everything the scripts say is searched for the private keys at the end.
# An expected refusal makes no error annotation in the run.
exec > >(tee "$work/output.log" | sed -u 's/^::error::/refused: /') 2>&1

mkdir "$work/src" "$work/keys"
git -C "$root" archive HEAD | tar -x -C "$work/src"
cd "$work/src"

# Three pairs: the distribution key the repository lists, one it does not,
# and one of the catalogue.
entry_of() { grep -m 1 '^{' "$work/keys/$1.txt"; }
go run ./cmd/release-tool keygen --out "$work/keys/unlisted.pem" >"$work/keys/unlisted.txt"
# The recipe of the runbook, deploy/roketlab/README.md, "Créer une paire".
(
  umask 077
  openssl genpkey -algorithm ed25519 -out "$work/keys/listed.pem"
  pub="$(openssl pkey -in "$work/keys/listed.pem" -pubout -outform DER | tail -c 32 | base64)"
  id="$(printf '%s' "$pub" | base64 -d | sha256sum | cut -c 1-16)"
  printf '{"key_id": "%s", "public_key": "%s", "note": "distribution signing key"}\n' "$id" "$pub" >"$work/keys/listed.txt"
)
go run ./cmd/catalog-tool keygen --out "$work/keys/catalogue.pem" >"$work/keys/catalogue.txt"
list() { printf '{"format": "%s", "keys": [%s]}\n' "$1" "$2"; }
list syncsave-release-keys-v1 "$(entry_of listed)" >packaging/keys/distribution.json
list syncsave-catalog-keys-v1 "$(entry_of catalogue)" >catalog/keys.json
CGO_ENABLED=0 go build -o "$work/release-tool" ./cmd/release-tool

# A small release: the names, kinds and targets of the real one.
release() { # DIR VERSION SEED
  mkdir -p "$1"
  : >"$1/files.txt"
  add() {
    printf '%s %s\n' "$3" "$4" | sha512sum | head -c 100 >"$1/$2"
    head -c 100000 /dev/zero >>"$1/$2"
    printf '%s %s %s %s\n' "$5" "$2" "$(stat -c %s "$1/$2")" "$(sha256sum "$1/$2" | cut -d ' ' -f 1)" >>"$1/files.txt"
  }
  add "$1" "SyncSave-$2-x64-setup.exe" "$3" setup "desktop windows-amd64"
  add "$1" "SyncSave-$2-x86_64.AppImage" "$3" appimage "desktop linux-amd64"
  add "$1" "syncsave-$2-linux-amd64" "$3" daemon "daemon linux-amd64"
  add "$1" "SyncSave-$2-arm64.muxzip" "$3" muos "muos linux-arm64"
  # The kind decky comes with story 4.7.
  if grep -q '"decky"' internal/core/releasesign/releasesign.go; then
    add "$1" "SyncSave-$2-decky.zip" "$3" decky "decky linux-amd64"
  else
    echo "::warning::release-tool does not know the kind decky yet (story 4.7): tested without it"
  fi
}
release "$work/files-9" 0.9.0 a
release "$work/files-10" 0.10.0 a
release "$work/files-10-other" 0.10.0 b

mkdir "$work/none"
docker build -q -f deploy/roketlab/release/Dockerfile --build-context "signed=$work/none" -t "$image" .
restrict=(--rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges
  --tmpfs /tmp:size=1m --memory 256m --pids-limit 64)

# --- The signature -----------------------------------------------------------
# As the job sign of release.yml: the key comes from the environment.
mkdir "$work/runner"
sign() { # KEY VERSION FILES OUT
  DISTRIBUTION_SIGNING_KEY="$(if [ "$1" != nothing ]; then cat "$work/keys/$1.pem"; fi)" VERSION="$2" \
    RELEASE_TOOL="$work/release-tool" RUNNER_TEMP="$work/runner" \
    "$root/.github/scripts/release-sign.sh" "$work/$3" "$work/$4"
}
no_key_left() {
  [ -z "$(ls -A "$work/runner")" ] || fail "the signature left a file in the folder of the runner"
}
sign listed 0.9.0 files-9 signed-9
sign listed 0.10.0 files-10 signed
sign listed 0.10.0 files-10-other signed-other
no_key_left
cp "$work/files-10/files.txt" "$work/files.txt"
step "releases signed with the key of the repository, the file of the key removed"

refused_sign() { # WHY KEY VERSION FILES
  if sign "$2" "$3" "$4" refused; then fail "signed although $1"; fi
  [ ! -e "$work/refused" ] || fail "something was left although $1"
  no_key_left
  step "signature refused: $1"
}
refused_sign "the repository does not list the key" unlisted 0.10.0 files-10
refused_sign "the key is the one of the catalogue" catalogue 0.10.0 files-10
refused_sign "the environment gives no key" nothing 0.10.0 files-10
refused_sign "the version is not X.Y.Z" listed v0.10.0 files-10
cp -r "$work/files-10" "$work/files-changed"
printf x >>"$work/files-changed/syncsave-0.10.0-linux-amd64"
refused_sign "a file changed since the ci listed it" listed 0.10.0 files-changed

# --- The placement -----------------------------------------------------------
place() { # SIGNED [docker arguments]
  local signed="$1"
  shift
  docker run "${restrict[@]}" -v "$volume:/releases" -v "$work/$signed:/incoming:ro" "$@" "$image" place.sh
}
in_volume() { docker run --rm --network none -v "$volume:/releases" "$image" "$@"; }
published() { in_volume release-tool verify --dir /releases | sed -n 's/^version: //p'; }
digests='find . -type f -exec sha256sum {} + | LC_ALL=C sort'
content() { in_volume sh -c "cd /releases && $digests"; }
want() { # SIGNED: the volume holds exactly this release
  [ "$(content)" = "$(cd "$work/$1" && eval "$digests")" ] || fail "the volume does not hold exactly $1"
}
fresh() { docker volume rm -f "$volume" >/dev/null; docker volume create "$volume" >/dev/null; }

fresh
place signed-9
want signed-9
[ "$(in_volume stat -c %a /releases/manifest.json)" = 644 ] || fail "the Service (65532) cannot read the manifest"
step "first version placed"
place signed-9
want signed-9
step "same version, same files: resumed"
# 0.10.0 is newer than 0.9.0: numbers, not text.
place signed --cpus 0.20
want signed
step "0.10.0 replaced 0.9.0, whose files are gone"

refused_place() { # WHY SIGNED
  local before
  before="$(content)"
  if place "$2"; then fail "placed although $1"; fi
  [ "$(content)" = "$before" ] || fail "the volume changed although $1"
  step "placement refused, volume unchanged: $1"
}
refused_place "the version is older" signed-9
refused_place "the same version has other files" signed-other
cp -r "$work/signed-9" "$work/signed-broken"
printf x >>"$work/signed-broken/syncsave-0.9.0-linux-amd64"
fresh
refused_place "a file does not match the manifest" signed-broken
"$work/release-tool" sign --key "$work/keys/unlisted.pem" --version 0.11.0 --out "$work/signed-unlisted" \
  --file "daemon:linux-amd64:$work/release-tool" >/dev/null
refused_place "the repository does not list the key" signed-unlisted

# --- Cut at every step ------------------------------------------------------
# cp, mv, rm and sync are replaced by a stub that kills the script at the
# n-th call, a cp half done; --init, since nothing kills process 1.
mkdir "$work/stub"
cat >"$work/stub/cp" <<'STUB'
#!/bin/sh
name=${0##*/}
n=$(($(cat /count/n) + 1))
echo "$n" >/count/n
if [ "$n" -eq "$CUT" ]; then
	if [ "$name" = cp ]; then head -c 1000 "$1" >"$2"; fi
	kill -9 "$PPID"
	exit 1
fi
exec /bin/busybox "$name" "$@"
STUB
chmod 0755 "$work/stub/cp"
for name in mv rm sync; do cp "$work/stub/cp" "$work/stub/$name"; done
docker volume create "$count" >/dev/null
cuts=0
seen=""
for cut in $(seq 1 60); do
  fresh
  place signed-9 >/dev/null
  docker run --rm --network none -v "$count:/count" "$image" sh -c 'echo 0 >/count/n'
  if place signed --init -e "CUT=$cut" -e PATH=/stub:/usr/local/bin:/usr/bin:/bin \
    -v "$work/stub:/stub:ro" -v "$count:/count" >"$work/cut.log" 2>&1; then
    want signed
    break
  fi
  cuts=$cut
  # verify reads the manifest, then every file it names, whole.
  version="$(published)" || fail "cut at step $cut, the published manifest names a file that is not whole"
  case "$version" in
  0.9.0 | 0.10.0) seen="$seen $version" ;;
  *) fail "cut at step $cut, version '$version' is published" ;;
  esac
  place signed >/dev/null
  want signed
done
if [ "$cuts" -lt 12 ] || [ "$cuts" -ge 60 ]; then fail "$cuts steps cut: the stub does not work"; fi
case "$seen" in
*0.9.0*0.10.0*) ;;
*) fail "the cuts never fell on both sides of the switch: $seen" ;;
esac
step "cut at each of $cuts steps: 0.9.0 or 0.10.0 whole every time, then completed"

# --- No private key anywhere -------------------------------------------------
docker create --name release-ci-export "$image" >/dev/null
docker export release-ci-export >"$work/image.tar"
docker rm release-ci-export >/dev/null
docker volume rm -f "$volume" "$count" >/dev/null
for name in listed unlisted catalogue; do
  secret="$(sed -n 2p "$work/keys/$name.pem")"
  [ "${#secret}" -ge 40 ] || fail "the key $name does not read"
  for where in output.log image.tar signed signed-9; do
    if grep -raqF -- "$secret" "$work/$where"; then fail "the private key $name is in $where"; fi
  done
done
if grep -q 'PRIVATE KEY-----' "$work/output.log"; then fail "a PEM header is in the output"; fi
rm -rf "$work/keys" "$work/image.tar"
step "no private key in the output, the image nor the releases"
step "PASS"
