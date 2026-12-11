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

# Story 6.4: an update cut by a power loss, on a card whose file system
# does not keep a rename whole, may leave the binary missing or empty; the
# binary of the previous version, kept as syncsave.old, goes back first.
if [ ! -s "$APP_DIR/syncsave" ] && [ -s "$APP_DIR/syncsave.old" ]; then
	if cp "$APP_DIR/syncsave.old" "$APP_DIR/syncsave.restore"; then
		chmod 0755 "$APP_DIR/syncsave.restore" 2>/dev/null || true
		mv -f "$APP_DIR/syncsave.restore" "$APP_DIR/syncsave" || rm -f "$APP_DIR/syncsave.restore"
	fi
fi

# Start the daemon in the background. A daemon that finds another one
# holding the lock of the state folder exits at once, so the lock is the
# only witness of a running daemon. No pid file: one kept on the card
# outlives a reboot, and its number then names another process.
"$APP_DIR/syncsave" daemon >>"$APP_DIR/state/daemon.log" 2>&1 &

# The console screen runs in the foreground until the player leaves it.
"$APP_DIR/syncsave" console
