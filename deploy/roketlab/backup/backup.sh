#!/bin/sh
# One copy of the Service (AD-20, E02-REQ-59): a pg_dump of the database,
# then the blobs volume, in one restic snapshot, encrypted by restic before
# it leaves roketlab (INV-10). The dump always comes before the blobs: a
# blob is written before its Version is committed and pruned at the
# earliest a day after it, so every Version of the dump finds its blob in
# the same snapshot.
#
# Environment:
#   RESTIC_REPOSITORY      restic repository, e.g. rclone:gdrive:syncsave-backup (required)
#   RESTIC_PASSWORD_FILE   file of the restic password (or RESTIC_PASSWORD)
#   DATABASE_URL_FILE      file holding the postgres:// URL of the database;
#                          without it, the PG* variables of libpq are used,
#                          with PGPASSWORD read from PGPASSWORD_FILE if set
#   RCLONE_CONFIG_SOURCE   read-only rclone.conf (Docker secret), copied to
#                          RCLONE_CONFIG when that file does not exist yet
#   BLOB_DIR               blobs volume, read-only (default /data/blobs)
#   STATE_DIR              state volume (default /state)
#
# Exit 0 and a new /state/last-success only when every step succeeded.
set -eu

blob_dir="${BLOB_DIR:-/data/blobs}"
state_dir="${STATE_DIR:-/state}"
work="$state_dir/work"
dump="$work/syncsave.dump"

log() { printf '%s backup: %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*"; }

: "${RESTIC_REPOSITORY:?set RESTIC_REPOSITORY}"

# rclone refreshes its Google token in its configuration file, and a Docker
# secret is read-only: rclone works on a writable copy.
if [ -n "${RCLONE_CONFIG_SOURCE:-}" ] && [ -n "${RCLONE_CONFIG:-}" ] && [ ! -s "$RCLONE_CONFIG" ]; then
	umask 077
	cp "$RCLONE_CONFIG_SOURCE" "$RCLONE_CONFIG"
fi

if [ -n "${PGPASSWORD_FILE:-}" ]; then
	PGPASSWORD="$(cat "$PGPASSWORD_FILE")"
	export PGPASSWORD
fi
set --
if [ -n "${DATABASE_URL_FILE:-}" ]; then
	set -- --dbname="$(cat "$DATABASE_URL_FILE")"
fi

umask 077
mkdir -p "$work"
# One copy at a time: a manual run during the nightly one would share the
# dump, and its exit would remove it. busybox flock, non-blocking.
exec 9>"$state_dir/backup.lock"
if ! flock -n 9; then
	log "a backup is already running"
	exit 1
fi
trap 'rm -f "$dump"' EXIT

# First run: create the repository, encrypted with the restic password.
if ! restic cat config >/dev/null 2>&1; then
	log "no repository yet: restic init"
	restic init
fi
# A copy stopped midway leaves a stale lock behind: remove it (restic
# unlock removes stale locks only).
restic unlock

# 1. The dump, before the blobs.
log "pg_dump"
pg_dump --format=custom --file="$dump" "$@"

# 2. One snapshot: the dump, then the blobs.
log "restic backup"
# The Service writes a blob through a .tmp-* file then renames it, and its
# pruner removes blobs: temporary files are excluded, and a file that
# vanishes during the read makes restic exit 3, snapshot created all the
# same, which is kept as a success with a warning. Any other failure fails
# the night.
code=0
restic backup --host syncsave --tag nightly --exclude '.tmp-*' "$dump" "$blob_dir" || code=$?
if [ "$code" -eq 3 ]; then
	log "warning: snapshot created, some files could not be read (removed during the copy)"
elif [ "$code" -ne 0 ]; then
	log "restic backup failed (exit $code)"
	exit "$code"
fi

# 3. Retention: 7 daily, 4 weekly, 6 monthly copies.
log "restic forget --prune"
restic forget --prune --host syncsave --tag nightly --keep-daily 7 --keep-weekly 4 --keep-monthly 6

# 4. Check of the repository structure (metadata, not the data packs).
log "restic check"
restic check

date +%s >"$state_dir/last-success.tmp"
mv "$state_dir/last-success.tmp" "$state_dir/last-success"
log "done"
