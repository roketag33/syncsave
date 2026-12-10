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
# folder. It starts no daemon: the application (mux_launch.sh) does, and
# the hook runs SyncSave in its own process when no daemon runs; a daemon
# started at boot comes with story 6.2.
set -u

APP_DIR=${SYNCSAVE_APP_DIR:-/mnt/mmc/MUOS/application/SyncSave}
export SYNCSAVE_APP_DIR="$APP_DIR"

CONF="$APP_DIR/syncsave.conf"
WRAPPER="$APP_DIR/hooks/retroarch-wrapper.sh"
# The real RetroArch is bound on a file named exactly retroarch, so that its
# process keeps the name the Daemon watches for (INV-3: no write into a save
# while the game runs).
REAL="$APP_DIR/run/real/retroarch"

# [HYPOTHÈSE : muOS ships RetroArch at /usr/bin/retroarch; the package
# configuration can override it with retroarch_bin.]
RETROARCH_BIN=/usr/bin/retroarch
if [ -f "$CONF" ]; then
	value=$(sed -n 's/^retroarch_bin=//p' "$CONF" | tail -n 1)
	if [ -n "$value" ]; then
		RETROARCH_BIN=$value
	fi
fi

mkdir -p "$APP_DIR/run/real" "$APP_DIR/state"

# The wrapper is bound once: when the real RetroArch already sits on
# run/real/retroarch, a second run of this script changes nothing.
bound=0
if grep -q " $REAL " /proc/mounts 2>/dev/null; then
	bound=1
fi

chmod 0755 "$WRAPPER" "$APP_DIR/syncsave" 2>/dev/null || true
# A wrapper or a binary that cannot run (a card mounted noexec) is never
# bound: every launch of RetroArch would fail.
if [ "$bound" -eq 0 ] && [ -f "$RETROARCH_BIN" ] && [ -x "$WRAPPER" ] && [ -x "$APP_DIR/syncsave" ]; then
	: >"$REAL"
	if mount --bind "$RETROARCH_BIN" "$REAL"; then
		if ! mount --bind "$WRAPPER" "$RETROARCH_BIN"; then
			# Never leave half a hook: the frontend keeps the real RetroArch.
			umount "$REAL" 2>/dev/null || true
		fi
	fi
fi

exit 0
