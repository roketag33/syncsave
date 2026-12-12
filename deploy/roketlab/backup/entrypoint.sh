#!/bin/sh
# Scheduler of syncsave-backup (AD-20, story 2.4). A shell loop rather than
# crond: busybox crond needs root, and the container runs as 65532 to read
# the blobs. The clock of the container only sets the operating hour of the
# copy, never a decision on a save (INV-6).
#
#   BACKUP_AT  hour of the nightly copy, HH:MM in TZ (default 03:30)
#   TZ         time zone of BACKUP_AT (default Europe/Paris)
#
# With arguments, runs them instead (docker run IMAGE backup.sh).
set -eu

if [ "$#" -gt 0 ]; then
	exec "$@"
fi

state_dir="${STATE_DIR:-/state}"
at="${BACKUP_AT:-03:30}"
case "$at" in
[0-2][0-9]:[0-5][0-9]) ;;
*)
	echo "BACKUP_AT must be HH:MM, got '$at'" >&2
	exit 2
	;;
esac
last_run_day="$state_dir/last-run-day"

log() { printf '%s entrypoint: %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*"; }

# minutes HH:MM prints the minutes since midnight (no octal: 08 is 8).
minutes() {
	h="${1%%:*}"
	m="${1#*:}"
	h="${h#0}"
	m="${m#0}"
	echo $((${h:-0} * 60 + ${m:-0}))
}
at_minutes="$(minutes "$at")"

# due tells whether the hour of the copy has come today.
due() { [ "$(minutes "$(date +%H:%M)")" -ge "$at_minutes" ]; }

trap 'log "stopping"; exit 0' TERM INT

# A fresh writable copy of the rclone configuration at each start (the
# Docker secret is read-only; rclone writes the refreshed token back).
if [ -n "${RCLONE_CONFIG_SOURCE:-}" ] && [ -n "${RCLONE_CONFIG:-}" ]; then
	if [ -r "$RCLONE_CONFIG_SOURCE" ]; then
		umask 077
		cp "$RCLONE_CONFIG_SOURCE" "$RCLONE_CONFIG"
	else
		log "cannot read $RCLONE_CONFIG_SOURCE: the copy will fail"
	fi
fi

run_backup() {
	if backup.sh; then
		log "copy succeeded"
	else
		log "copy failed: retried at the next scheduled time"
	fi
}

# A container started without a recent success copies at once.
if ! healthcheck.sh >/dev/null 2>&1; then
	log "no successful copy in the last ${BACKUP_MAX_AGE_HOURS:-26} h: copying now"
	run_backup
	# Started after the hour: this copy is the one of the day.
	if due; then
		date +%F >"$last_run_day"
	fi
fi

log "nightly copy at $at (${TZ:-UTC})"
while :; do
	today="$(date +%F)"
	done_day="$(cat "$last_run_day" 2>/dev/null || true)"
	# Once a day, at or after the hour: a minute skipped while a copy ran
	# does not skip the day.
	if [ "$done_day" != "$today" ] && due; then
		printf '%s\n' "$today" >"$last_run_day"
		run_backup
	fi
	sleep 60 &
	wait $! || true
done
