#!/bin/sh
# Uninstalls the SyncSave Daemon alone for the current user (story 4.1,
# E04-REQ-27):
#
#   ./uninstall-daemon.sh
#
# Stops and disables its systemd user unit when a user manager answers, then
# removes two files: the binary ~/.local/bin/syncsave and the unit
# ${XDG_CONFIG_HOME:-~/.config}/systemd/user/syncsave.service.
#
# It keeps the state folder of the Daemon ($XDG_STATE_HOME/syncsave, by
# default ~/.local/state/syncsave) and every save folder (INV-3): no folder
# is removed.
set -eu

name=syncsave
unit_name=syncsave.service

fail() {
	echo "uninstall-daemon: $*" >&2
	exit 1
}

[ -n "${HOME:-}" ] || fail "HOME is not set"
case $HOME in
/*) ;;
*) fail "HOME is not an absolute path" ;;
esac

config_home=${XDG_CONFIG_HOME:-}
case $config_home in
/*) ;;
*) config_home="$HOME/.config" ;;
esac
state_home=${XDG_STATE_HOME:-}
case $state_home in
/*) ;;
*) state_home="$HOME/.local/state" ;;
esac

bin="$HOME/.local/bin/$name"
unit="$config_home/systemd/user/$unit_name"

manager=0
if command -v systemctl >/dev/null 2>&1 && systemctl --user show-environment >/dev/null 2>&1; then
	manager=1
	# A unit already stopped, disabled or absent is not an error.
	systemctl --user disable --now "$unit_name" >/dev/null 2>&1 || true
fi

# Only these two files: rm without -r never removes a folder.
rm -f -- "$bin" "$unit"

if [ "$manager" = 1 ]; then
	systemctl --user daemon-reload || true
	systemctl --user reset-failed "$unit_name" >/dev/null 2>&1 || true
fi

echo "Removed the Daemon ($bin) and its systemd user unit ($unit)."
echo "Kept the state folder of the Daemon: $state_home/$name"
echo "Kept every save folder: no save was removed."
