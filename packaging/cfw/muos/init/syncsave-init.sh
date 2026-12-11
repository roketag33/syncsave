#!/bin/sh
# SyncSave boot hook for muOS.
#
# [HYPOTHÈSE : muOS runs every script of MUOS/init at boot, as root, before
# the frontend starts; to confirm on a real console.]
#
# It places two wrappers with bind mounts: the RetroArch wrapper over the
# declared RetroArch binary, so that every game launched by the frontend
# goes through the SyncSave gate first, and the halt wrapper over the
# declared shutdown script, so that the saves left to send go out before
# the console powers off. Bind mounts live in memory only: nothing is
# written to the files of the firmware, and a reboot without this script
# restores the original files. The script writes nothing outside the
# application folder. It then starts the background daemon, which sends
# the queued saves and catches up when the Wi-Fi comes back; the daemon
# exits at once when the console has no account yet, or when another
# daemon holds the lock of the state folder.
set -u

APP_DIR=${SYNCSAVE_APP_DIR:-/mnt/mmc/MUOS/application/SyncSave}
export SYNCSAVE_APP_DIR="$APP_DIR"

CONF="$APP_DIR/syncsave.conf"
RETROARCH_WRAPPER="$APP_DIR/hooks/retroarch-wrapper.sh"
HALT_WRAPPER="$APP_DIR/hooks/halt-wrapper.sh"
# The real RetroArch is bound on a file named exactly retroarch, so that its
# process keeps the name the Daemon watches for (INV-3: no write into a save
# while the game runs).
RETROARCH_REAL="$APP_DIR/run/real/retroarch"
HALT_REAL="$APP_DIR/run/real/halt"

# conf_value KEY prints the last value of KEY in the configuration, empty
# when the key or the file is absent. A configuration edited on Windows
# ends its lines with CR.
conf_value() {
	if [ -f "$CONF" ]; then
		sed -n "s/^$1=//p" "$CONF" | tr -d '\r' | tail -n 1
	fi
}

# [HYPOTHÈSE : muOS ships RetroArch at /usr/bin/retroarch; the package
# configuration can override it with retroarch_bin.]
RETROARCH_BIN=/usr/bin/retroarch
value=$(conf_value retroarch_bin)
if [ -n "$value" ]; then
	RETROARCH_BIN=$value
fi

# [HYPOTHÈSE : chemin du script d'arrêt de muOS, appelé avant l'envoi de
# SIGTERM à tous les processus]
# The package configuration declares it with halt_script; an empty or
# absent value places no shutdown hook.
HALT_SCRIPT=$(conf_value halt_script)

mkdir -p "$APP_DIR/run/real" "$APP_DIR/state"

# Story 6.4: an update cut by a power loss, on a card whose file system
# does not keep a rename whole, may leave the binary missing or empty; the
# binary of the previous version, kept as syncsave.old, goes back before
# anything runs it.
if [ ! -s "$APP_DIR/syncsave" ] && [ -s "$APP_DIR/syncsave.old" ]; then
	if cp "$APP_DIR/syncsave.old" "$APP_DIR/syncsave.restore"; then
		chmod 0755 "$APP_DIR/syncsave.restore" 2>/dev/null || true
		mv -f "$APP_DIR/syncsave.restore" "$APP_DIR/syncsave" || rm -f "$APP_DIR/syncsave.restore"
	fi
fi

chmod 0755 "$RETROARCH_WRAPPER" "$HALT_WRAPPER" "$APP_DIR/syncsave" 2>/dev/null || true

# hook DECLARED WRAPPER REAL binds the file DECLARED onto REAL, then
# WRAPPER over DECLARED, once.
#
# The hook is in place when REAL is not empty (only a bind mount fills it:
# this script creates it empty and never writes into it), or when DECLARED
# already is the wrapper. A second run then changes nothing: above all it
# never writes to REAL, which would write through the bind into the real
# file, and never binds the wrapper onto itself. The content, not
# /proc/mounts, is the witness: /proc/mounts escapes spaces and shows
# resolved paths. [HYPOTHÈSE : the busybox of muOS has cmp; without it,
# the first witness alone protects.]
#
# A wrapper or a binary that cannot run (a card mounted noexec) is never
# bound: every call of the declared file would fail. Half a hook is
# undone: the firmware keeps its real file.
hook() {
	hook_declared=$1
	hook_wrapper=$2
	hook_real=$3
	if [ -s "$hook_real" ] || cmp -s "$hook_wrapper" "$hook_declared" 2>/dev/null; then
		return 0
	fi
	if [ ! -f "$hook_declared" ] || [ ! -x "$hook_wrapper" ] || [ ! -x "$APP_DIR/syncsave" ]; then
		return 0
	fi
	if [ ! -e "$hook_real" ]; then
		: >"$hook_real"
	fi
	if [ -f "$hook_real" ] && [ ! -s "$hook_real" ] && mount --bind "$hook_declared" "$hook_real"; then
		if ! mount --bind "$hook_wrapper" "$hook_declared"; then
			umount "$hook_real" 2>/dev/null || true
		fi
	fi
	return 0
}

hook "$RETROARCH_BIN" "$RETROARCH_WRAPPER" "$RETROARCH_REAL"
if [ -n "$HALT_SCRIPT" ]; then
	hook "$HALT_SCRIPT" "$HALT_WRAPPER" "$HALT_REAL"
fi

# The background daemon. No pid file: the lock of the state folder is the
# only witness of a running daemon.
if [ -x "$APP_DIR/syncsave" ]; then
	"$APP_DIR/syncsave" daemon --if-enrolled >>"$APP_DIR/state/daemon.log" 2>&1 &
fi

exit 0
