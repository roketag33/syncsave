#!/bin/sh
# SyncSave boot hook for muOS.
#
# [HYPOTHÈSE : muOS runs every script of MUOS/init at boot, as root, before
# the frontend starts; to confirm on a real console.]
#
# It places the RetroArch wrapper over the declared RetroArch binary with
# bind mounts, so that every game launched by the frontend goes through the
# SyncSave gate first. Bind mounts live in memory only: nothing is written
# to the files of the firmware, and a reboot without this script restores
# the original RetroArch. The script writes nothing outside the application
# folder.
set -u

APP_DIR=${SYNCSAVE_APP_DIR:-/mnt/mmc/MUOS/application/SyncSave}
export SYNCSAVE_APP_DIR="$APP_DIR"

CONF="$APP_DIR/syncsave.conf"
WRAPPER="$APP_DIR/hooks/retroarch-wrapper.sh"
REAL="$APP_DIR/run/retroarch.real"

# [HYPOTHÈSE : muOS ships RetroArch at /usr/bin/retroarch; the package
# configuration can override it with retroarch_bin.]
RETROARCH_BIN=/usr/bin/retroarch
if [ -f "$CONF" ]; then
	value=$(sed -n 's/^retroarch_bin=//p' "$CONF" | tail -n 1)
	if [ -n "$value" ]; then
		RETROARCH_BIN=$value
	fi
fi

mkdir -p "$APP_DIR/run" "$APP_DIR/state"

# The wrapper is bound once: when the real RetroArch already sits on
# run/retroarch.real, a second run of this script changes nothing.
bound=0
if grep -q " $REAL " /proc/mounts 2>/dev/null; then
	bound=1
fi

if [ "$bound" -eq 0 ] && [ -f "$RETROARCH_BIN" ] && [ -f "$WRAPPER" ]; then
	chmod 0755 "$WRAPPER" 2>/dev/null || true
	: >"$REAL"
	if mount --bind "$RETROARCH_BIN" "$REAL"; then
		if ! mount --bind "$WRAPPER" "$RETROARCH_BIN"; then
			# Never leave half a hook: the frontend keeps the real RetroArch.
			umount "$REAL" 2>/dev/null || true
		fi
	fi
fi

# Start the daemon in the background, sharing the pid file of mux_launch.sh.
PID_FILE="$APP_DIR/run/daemon.pid"
running=0
if [ -f "$PID_FILE" ]; then
	pid=$(cat "$PID_FILE" 2>/dev/null || true)
	if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
		running=1
	fi
fi
if [ "$running" -eq 0 ] && [ -x "$APP_DIR/syncsave" ]; then
	"$APP_DIR/syncsave" daemon >>"$APP_DIR/state/daemon.log" 2>&1 &
	echo "$!" >"$PID_FILE"
fi

exit 0
