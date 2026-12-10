#!/bin/sh
# HELP: SyncSave — sync your in-game saves
# ICON: syncsave
#
# muOS application launcher for SyncSave.
# [HYPOTHÈSE : muOS lists every folder of MUOS/application holding a
# mux_launch.sh and reads the "# HELP:" and "# ICON:" headers of that file;
# to confirm on a real console.]
set -u

APP_DIR=$(cd "$(dirname "$0")" && pwd)
export SYNCSAVE_APP_DIR="$APP_DIR"

mkdir -p "$APP_DIR/run" "$APP_DIR/state"

# Start the daemon in the background unless one already runs. The pid file
# is the only witness: the daemon is alive when its pid answers kill -0.
PID_FILE="$APP_DIR/run/daemon.pid"
running=0
if [ -f "$PID_FILE" ]; then
	pid=$(cat "$PID_FILE" 2>/dev/null || true)
	if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
		running=1
	fi
fi
if [ "$running" -eq 0 ]; then
	"$APP_DIR/syncsave" daemon >>"$APP_DIR/state/daemon.log" 2>&1 &
	echo "$!" >"$PID_FILE"
fi

# The console screen runs in the foreground until the player leaves it.
"$APP_DIR/syncsave" console
