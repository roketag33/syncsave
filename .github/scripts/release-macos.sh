#!/usr/bin/env bash
# Puts the signed application for Mac in the place of the one of the ci, among
# the files of a release, before release-sign.sh signs them all: the manifest
# then names the file players get.
#
#   .github/scripts/release-macos.sh SIGNED.dmg FILES_DIR
#
#   SIGNED_SHA256   the digest the job macos gave
#   VERSION         X.Y.Z
set -euo pipefail

fail() { echo "::error::$*"; exit 1; }
image="${1:?usage: release-macos.sh SIGNED.dmg FILES_DIR}"
files="${2:?usage: release-macos.sh SIGNED.dmg FILES_DIR}"
name="SyncSave-$VERSION-macos.dmg"
sum="$(sha256sum "$image" | cut -d ' ' -f 1)"
[ "$sum" = "${SIGNED_SHA256:?}" ] || fail "the signed disk image is not the one of the job macos"
[ "$(grep -c "^desktop darwin-universal $name " "$files/files.txt")" -eq 1 ] || fail "files.txt does not name $name"
install -m 0644 "$image" "$files/$name"
sed -i "s/^desktop darwin-universal $name .*/desktop darwin-universal $name $(stat -c %s "$image") $sum/" "$files/files.txt"
echo "$name is the signed one: $sum"
