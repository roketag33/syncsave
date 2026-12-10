#!/bin/sh
# RetroArch wrapper of SyncSave, bound over the RetroArch binary by
# MUOS/init/syncsave-init.sh.
#
# Before the game: the gate prepares the saves (and may show the console
# screen); it never blocks the launch. After the game: finish sends the
# new saves in the background, without any screen.
set -u

APP_DIR=${SYNCSAVE_APP_DIR:-/mnt/mmc/MUOS/application/SyncSave}
export SYNCSAVE_APP_DIR="$APP_DIR"
REAL=${SYNCSAVE_RETROARCH_REAL:-$APP_DIR/run/real/retroarch}

# A hook bound twice would put this wrapper on run/real/retroarch too: each
# launch would then start the wrapper again, without end. It stops there.
if cmp -s "$0" "$REAL" 2>/dev/null; then
	echo "syncsave: the RetroArch hook points to itself; reboot the console to restore RetroArch" >&2
	exit 1
fi

"$APP_DIR/syncsave" console gate retroarch || true

# Not exec: finish must run once RetroArch has quit.
"$REAL" "$@"
code=$?

"$APP_DIR/syncsave" finish retroarch >/dev/null 2>&1 &

exit "$code"
