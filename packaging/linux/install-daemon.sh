#!/bin/sh
# Installs the SyncSave Daemon alone for the current user, without root
# (story 4.1, E04-REQ-25), on a device without a window:
#
#   ./install-daemon.sh
#
# Copies the Daemon found next to this script to ~/.local/bin/syncsave (the
# path its systemd user unit starts) and the unit syncsave.service to
# ${XDG_CONFIG_HOME:-~/.config}/systemd/user, then, when a systemd user
# manager answers, enables the unit and (re)starts the Daemon. Running it
# again updates the binary in place.
#
# It never touches the state folder of the Daemon ($XDG_STATE_HOME/syncsave,
# by default ~/.local/state/syncsave) nor any save folder.
set -eu

name=syncsave
unit_name=syncsave.service

fail() {
	echo "install-daemon: $*" >&2
	exit 1
}

[ -n "${HOME:-}" ] || fail "HOME is not set"
case $HOME in
/*) ;;
*) fail "HOME is not an absolute path" ;;
esac

here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
src_bin="$here/$name"
src_unit="$here/$unit_name"
[ -f "$src_bin" ] || fail "$src_bin is missing: run this script from the extracted archive"
[ -f "$src_unit" ] || fail "$src_unit is missing: run this script from the extracted archive"

# The unit starts %h/.local/bin/syncsave: the binary goes there, whatever
# XDG_BIN_HOME says. XDG_CONFIG_HOME counts only when absolute, as systemd
# reads it.
bin_dir="$HOME/.local/bin"
config_home=${XDG_CONFIG_HOME:-}
case $config_home in
/*) ;;
*) config_home="$HOME/.config" ;;
esac
unit_dir="$config_home/systemd/user"

tmp_bin=''
tmp_unit=''
cleanup() {
	if [ -n "$tmp_bin" ]; then rm -f -- "$tmp_bin"; fi
	if [ -n "$tmp_unit" ]; then rm -f -- "$tmp_unit"; fi
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

mkdir -p -- "$bin_dir" "$unit_dir"

# Each file is written beside its target, then renamed over it: a running
# Daemon keeps its old file until it restarts, and a failure leaves the
# installed version whole.
tmp_bin=$(mktemp "$bin_dir/.$name.XXXXXX")
cp -- "$src_bin" "$tmp_bin"
chmod 0755 "$tmp_bin"
mv -f -- "$tmp_bin" "$bin_dir/$name"
tmp_bin=''

tmp_unit=$(mktemp "$unit_dir/.$unit_name.XXXXXX")
cp -- "$src_unit" "$tmp_unit"
chmod 0644 "$tmp_unit"
mv -f -- "$tmp_unit" "$unit_dir/$unit_name"
tmp_unit=''

echo "Installed the Daemon: $bin_dir/$name"
echo "Installed its systemd user unit: $unit_dir/$unit_name"

if command -v systemctl >/dev/null 2>&1 && systemctl --user show-environment >/dev/null 2>&1; then
	systemctl --user daemon-reload
	systemctl --user enable "$unit_name"
	# restart rather than enable --now: on a reinstall, the Daemon already
	# running must start the new binary.
	systemctl --user restart "$unit_name"
	echo "The Daemon runs and starts with your session: systemctl --user status $unit_name"
else
	echo "No systemd user manager answered. Start the Daemon with:"
	echo "  systemctl --user daemon-reload && systemctl --user enable --now $unit_name"
	echo "or run it yourself: $bin_dir/$name daemon"
fi
