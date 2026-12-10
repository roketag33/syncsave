#!/bin/sh
# RetroArch wrapper of SyncSave, bound over the RetroArch binary by
# MUOS/init/syncsave-init.sh.
#
# Before the game: the gate prepares the saves (and may show the console
# screen); it never blocks the launch, unless the player cancels it. After the game: finish sends the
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

# The gate exits 3 only when the player cancelled the launch with B: no
# game, so nothing to finish. Any other code, errors included, launches
# the game as before.
gate=0
"$APP_DIR/syncsave" console gate retroarch || gate=$?
if [ "$gate" -eq 3 ]; then
	exit 0
fi

# Not exec: finish must run once RetroArch has quit.
"$REAL" "$@"
code=$?

"$APP_DIR/syncsave" finish retroarch >/dev/null 2>&1 &

exit "$code"
