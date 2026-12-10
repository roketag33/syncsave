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
	# A configuration edited on Windows ends its lines with CR.
	value=$(sed -n 's/^retroarch_bin=//p' "$CONF" | tr -d '\r' | tail -n 1)
	if [ -n "$value" ]; then
		RETROARCH_BIN=$value
	fi
fi

mkdir -p "$APP_DIR/run/real" "$APP_DIR/state"

# The wrapper is bound once. The hook is in place when run/real/retroarch
# is not empty (only a bind mount fills it: this script creates it empty
# and never writes into it), or when the declared RetroArch already is the
# wrapper. A second run then changes nothing: above all it never writes to
# run/real/retroarch, which would write through the bind into the real
# RetroArch, and never binds the wrapper onto itself. The content, not
# /proc/mounts, is the witness: /proc/mounts escapes spaces and shows
# resolved paths. [HYPOTHÈSE : the busybox of muOS has cmp; without it,
# the first witness alone protects.]
bound=0
if [ -s "$REAL" ] || cmp -s "$WRAPPER" "$RETROARCH_BIN" 2>/dev/null; then
	bound=1
fi

chmod 0755 "$WRAPPER" "$APP_DIR/syncsave" 2>/dev/null || true
# A wrapper or a binary that cannot run (a card mounted noexec) is never
# bound: every launch of RetroArch would fail.
if [ "$bound" -eq 0 ] && [ -f "$RETROARCH_BIN" ] && [ -x "$WRAPPER" ] && [ -x "$APP_DIR/syncsave" ]; then
	if [ ! -e "$REAL" ]; then
		: >"$REAL"
	fi
	if [ -f "$REAL" ] && [ ! -s "$REAL" ] && mount --bind "$RETROARCH_BIN" "$REAL"; then
		if ! mount --bind "$WRAPPER" "$RETROARCH_BIN"; then
			# Never leave half a hook: the frontend keeps the real RetroArch.
			umount "$REAL" 2>/dev/null || true
		fi
	fi
fi

exit 0
