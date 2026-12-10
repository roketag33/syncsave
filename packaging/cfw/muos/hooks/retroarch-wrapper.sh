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

"$APP_DIR/syncsave" console gate retroarch || true

# Not exec: finish must run once RetroArch has quit.
"$REAL" "$@"
code=$?

"$APP_DIR/syncsave" finish retroarch >/dev/null 2>&1 &

exit "$code"
