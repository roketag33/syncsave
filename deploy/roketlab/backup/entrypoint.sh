#!/bin/sh
# Scheduler of syncsave-backup (AD-20, story 2.4). A shell loop rather than
# crond: busybox crond needs root, and the container runs as 65532 to read
# the blobs. The clock of the container only sets the operating hour of the
# copy, never a decision on a save (INV-6).
#
#   BACKUP_AT             hour of the nightly copy, HH:MM in TZ (default 03:30)
#   TZ                    time zone of BACKUP_AT (default Europe/Paris)
#   BACKUP_RETRY_MINUTES  delay before a failed copy is tried again, the
#                         same day, from BACKUP_AT on (default 60)
#   BACKUP_TICK_SECONDS   period of the loop (default 60; the CI shortens it)
#
# With arguments, runs them instead (docker run IMAGE backup.sh).
set -eu

if [ "$#" -gt 0 ]; then
	exec "$@"
fi

state_dir="${STATE_DIR:-/state}"
at="${BACKUP_AT:-03:30}"
case "$at" in
[01][0-9]:[0-5][0-9] | 2[0-3]:[0-5][0-9]) ;;
*)
	echo "BACKUP_AT must be HH:MM, got '$at'" >&2
	exit 2
	;;
esac
retry_minutes="${BACKUP_RETRY_MINUTES:-60}"
tick="${BACKUP_TICK_SECONDS:-60}"
case "$retry_minutes$tick" in
'' | *[!0-9]*)
	echo "BACKUP_RETRY_MINUTES and BACKUP_TICK_SECONDS must be whole numbers" >&2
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
# Docker secret is read-only; rclone writes the refreshed token back). The
# refresh lost at a restart is harmless: the copy keeps the refresh token
# of rclone authorize, which Google does not rotate, and rclone gets a new
# access token from it.
if [ -n "${RCLONE_CONFIG_SOURCE:-}" ] && [ -n "${RCLONE_CONFIG:-}" ]; then
	if [ -r "$RCLONE_CONFIG_SOURCE" ]; then
		umask 077
		cp "$RCLONE_CONFIG_SOURCE" "$RCLONE_CONFIG"
	else
		log "cannot read $RCLONE_CONFIG_SOURCE: the copy will fail"
	fi
fi

# The earliest time, in seconds since the epoch, of the next attempt after
# a failure.
next_try=0

# run_backup DAY runs one copy. Success marks DAY (when given) as done;
# failure leaves the day open and delays the next attempt by
# BACKUP_RETRY_MINUTES, so a failed night is tried again the same day
# instead of the next night (review 2.4).
run_backup() {
	if backup.sh; then
		log "copy succeeded"
		if [ -n "$1" ]; then
			printf '%s\n' "$1" >"$last_run_day"
		fi
		return 0
	fi
	next_try=$(($(date +%s) + retry_minutes * 60))
	log "copy failed: tried again in $retry_minutes min"
	return 1
}

# A container started without a recent success copies at once. Started
# after the hour, this copy is the one of the day.
if ! healthcheck.sh >/dev/null 2>&1; then
	log "no successful copy in the last ${BACKUP_MAX_AGE_HOURS:-26} h: copying now"
	day=""
	if due; then
		day="$(date +%F)"
	fi
	run_backup "$day" || true
fi

log "nightly copy at $at (${TZ:-UTC})"
while :; do
	today="$(date +%F)"
	done_day="$(cat "$last_run_day" 2>/dev/null || true)"
	# Once a day, at or after the hour: a minute skipped while a copy ran
	# does not skip the day. The day is captured before the copy, which
	# may end after midnight.
	if [ "$done_day" != "$today" ] && due && [ "$(date +%s)" -ge "$next_try" ]; then
		run_backup "$today" || true
	fi
	sleep "$tick" &
	wait $! || true
done
