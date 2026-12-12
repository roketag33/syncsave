#!/bin/sh
# Health of syncsave-backup (AD-21, E02-REQ-59): healthy when the last
# successful copy is less than BACKUP_MAX_AGE_HOURS hours old (default 26),
# unhealthy when it is older or when no copy ever succeeded. The clock of
# the container only serves this operating check, never a decision on a
# save (INV-6).
set -eu

state_dir="${STATE_DIR:-/state}"
max_hours="${BACKUP_MAX_AGE_HOURS:-26}"
stamp="$state_dir/last-success"

if [ ! -s "$stamp" ]; then
	echo "no successful copy yet"
	exit 1
fi
last="$(cat "$stamp")"
case "$last" in
'' | *[!0-9]*)
	echo "unreadable $stamp"
	exit 1
	;;
esac
age=$(($(date +%s) - last))
if [ "$age" -ge $((max_hours * 3600)) ]; then
	echo "last successful copy $((age / 3600)) h ago, more than $max_hours h"
	exit 1
fi
echo "last successful copy $((age / 60)) min ago"
exit 0
