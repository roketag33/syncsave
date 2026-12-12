#!/bin/sh
# restore.sh SNAPSHOT DIR: restores a restic snapshot of syncsave-backup
# (an id, or "latest") into the empty folder DIR, laid out as
#   DIR/syncsave.dump   the pg_dump of the database
#   DIR/blobs/          the content of the blobs volume (syncsave/<player>/v/...)
# then restore-check.sh DIR checks it against an empty database (README.md,
# "Exercice de restauration", E02-REQ-60). Needs the same RESTIC_* and rclone
# settings as backup.sh.
set -eu

if [ "$#" -ne 2 ]; then
	echo "usage: restore.sh SNAPSHOT|latest DIR" >&2
	exit 2
fi
snapshot="$1"
target="$2"

: "${RESTIC_REPOSITORY:?set RESTIC_REPOSITORY}"

if [ -n "${RCLONE_CONFIG_SOURCE:-}" ] && [ -n "${RCLONE_CONFIG:-}" ] && [ ! -s "$RCLONE_CONFIG" ]; then
	umask 077
	cp "$RCLONE_CONFIG_SOURCE" "$RCLONE_CONFIG"
fi

mkdir -p "$target"
if [ -n "$(ls -A "$target")" ]; then
	echo "$target is not empty" >&2
	exit 1
fi

# The snapshot keeps the paths of the container: /state/work/syncsave.dump
# and /data/blobs. They are restored aside, then moved into place.
staging="$target/.restic-restore"
restic restore "$snapshot" --host syncsave --target "$staging"

dump="$staging${STATE_DIR:-/state}/work/syncsave.dump"
blobs="$staging${BLOB_DIR:-/data/blobs}"
if [ ! -f "$dump" ] || [ ! -d "$blobs" ]; then
	echo "the snapshot holds no syncsave.dump or no blobs folder" >&2
	exit 1
fi
mv "$dump" "$target/syncsave.dump"
mv "$blobs" "$target/blobs"
rm -rf "$staging"
echo "restored $snapshot into $target: syncsave.dump and blobs/"
