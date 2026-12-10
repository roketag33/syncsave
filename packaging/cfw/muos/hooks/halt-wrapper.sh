#!/bin/sh
# Shutdown wrapper of SyncSave, bound over the muOS shutdown script by
# MUOS/init/syncsave-init.sh.
#
# Before the console powers off, syncsave shutdown sends the saves left in
# the queue (bounded to 20 s on its side, always exit 0); then the real
# shutdown script runs with the same arguments. Nothing here may block the
# power-off: the exit code of SyncSave is ignored.
set -u

APP_DIR=${SYNCSAVE_APP_DIR:-/mnt/mmc/MUOS/application/SyncSave}
export SYNCSAVE_APP_DIR="$APP_DIR"
REAL=${SYNCSAVE_HALT_REAL:-$APP_DIR/run/real/halt}

# A hook bound twice would put this wrapper on run/real/halt too: it would
# then start itself without end. It stops there.
if cmp -s "$0" "$REAL" 2>/dev/null; then
	echo "syncsave: the shutdown hook points to itself; reboot the console to restore it" >&2
	exit 1
fi

# timeout is a second bound, should syncsave shutdown ever hang. Old
# busybox builds want "timeout -t SECONDS"; the working syntax is tried on
# true first. Without either, syncsave shutdown runs alone: it bounds
# itself at 20 s.
if command -v timeout >/dev/null 2>&1 && timeout 25 true >/dev/null 2>&1; then
	timeout 25 "$APP_DIR/syncsave" shutdown || true
elif command -v timeout >/dev/null 2>&1 && timeout -t 25 true >/dev/null 2>&1; then
	timeout -t 25 "$APP_DIR/syncsave" shutdown || true
else
	"$APP_DIR/syncsave" shutdown || true
fi

if [ ! -s "$REAL" ]; then
	echo "syncsave: the real shutdown script is missing at $REAL" >&2
	exit 0
fi
if [ -x "$REAL" ]; then
	exec "$REAL" "$@"
fi
# A shutdown script without the executable bit is called through sh.
exec sh "$REAL" "$@"
