#!/bin/sh
# CI test of the Daemon-only archive (story 4.1, E04-REQ-25, E04-REQ-27):
#
#   sh packaging/linux/test-install.sh dist/syncsave-<version>-linux-amd64.tar.gz
#
# Extracts the archive, runs install-daemon.sh with a temporary HOME, checks
# the binary and the systemd user unit in place and runs systemd-analyze
# verify on the installed unit, simulates a synchronised device (a state
# folder and a save folder), runs uninstall-daemon.sh, then checks that the
# binary and the unit are gone while the state folder and the save folder
# are still there byte for byte (INV-3). A second round runs without a
# systemd user manager and with XDG_CONFIG_HOME set.
#
# The user manager of the runner is never reached: a stub systemctl, first
# on PATH, records the calls of the scripts; XDG_RUNTIME_DIR is an empty
# folder and DBUS_SESSION_BUS_ADDRESS is unset.
set -eu

fail() {
	echo "test-install: FAIL: $*" >&2
	exit 1
}

step() {
	echo "test-install: $*"
}

[ "$#" -eq 1 ] || fail "usage: test-install.sh ARCHIVE"
archive=$1
[ -f "$archive" ] || fail "archive $archive not found"
case $archive in
/*) ;;
*) archive="$(pwd)/$archive" ;;
esac
command -v systemd-analyze >/dev/null 2>&1 || fail "systemd-analyze is not installed"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM

# --- The archive -----------------------------------------------------------

mkdir "$work/extract"
tar -xzf "$archive" -C "$work/extract"
pkg=$(find "$work/extract" -maxdepth 2 -type f -name install-daemon.sh | head -n 1)
[ -n "$pkg" ] || fail "install-daemon.sh is not in the archive"
pkg=$(dirname -- "$pkg")
for f in syncsave syncsave.service install-daemon.sh uninstall-daemon.sh; do
	[ -f "$pkg/$f" ] || fail "the archive lacks $f"
done
for f in syncsave install-daemon.sh uninstall-daemon.sh; do
	[ -x "$pkg/$f" ] || fail "$f is not executable in the archive"
done
count=$(find "$pkg" -type f | wc -l)
[ "$count" -eq 4 ] || fail "the archive holds $count files, expected the Daemon, its unit and the two scripts"
step "archive content checked"

# --- An isolated user ------------------------------------------------------

mkdir "$work/fakebin"
cat >"$work/fakebin/systemctl" <<'EOF'
#!/bin/sh
# Stub of systemctl: records each call, and answers as a running user
# manager unless FAKE_SYSTEMCTL_DOWN is 1.
printf '%s\n' "$*" >>"$FAKE_SYSTEMCTL_LOG"
if [ "${FAKE_SYSTEMCTL_DOWN:-0}" = 1 ]; then
	exit 1
fi
exit 0
EOF
chmod 0755 "$work/fakebin/systemctl"

export HOME="$work/home"
mkdir "$HOME"
unset XDG_CONFIG_HOME XDG_DATA_HOME XDG_BIN_HOME DBUS_SESSION_BUS_ADDRESS
export XDG_STATE_HOME="$HOME/.local/state"
export XDG_RUNTIME_DIR="$work/run"
mkdir -m 0700 "$XDG_RUNTIME_DIR"
export PATH="$work/fakebin:$PATH"
export FAKE_SYSTEMCTL_LOG="$work/systemctl.log"
export FAKE_SYSTEMCTL_DOWN=0

bin="$HOME/.local/bin/syncsave"
unit="$HOME/.config/systemd/user/syncsave.service"
state="$XDG_STATE_HOME/syncsave"
saves="$HOME/Emulation/saves/game-one"

# called LINE: the stub systemctl received exactly this call.
called() {
	grep -Fxq -e "$1" "$FAKE_SYSTEMCTL_LOG" || {
		cat "$FAKE_SYSTEMCTL_LOG" >&2
		fail "systemctl was not called with: $1"
	}
}

# run NAME SCRIPT: runs a script of the archive, its output kept in
# $work/NAME.out and shown on failure.
run() {
	: >"$FAKE_SYSTEMCTL_LOG"
	if ! "$2" >"$work/$1.out" 2>&1; then
		cat "$work/$1.out" >&2
		fail "$1: $(basename -- "$2") failed"
	fi
	cat "$work/$1.out"
}

# snapshot DIR: one line per entry of DIR, with the SHA-256 of each file.
snapshot() {
	(
		cd "$1"
		find . -mindepth 1 -type d | LC_ALL=C sort
		find . -type f -exec sha256sum {} + | LC_ALL=C sort -k 2
	)
}

# --- Round 1: install with a user manager ----------------------------------

run install-1 "$pkg/install-daemon.sh"
[ -f "$bin" ] || fail "the Daemon is not installed at $bin"
cmp -s "$pkg/syncsave" "$bin" || fail "the installed Daemon differs from the archive's"
[ "$(stat -c %a "$bin")" = 755 ] || fail "the installed Daemon is not mode 0755"
[ -f "$unit" ] || fail "the unit is not installed at $unit"
cmp -s "$pkg/syncsave.service" "$unit" || fail "the installed unit differs from the archive's"
called "--user show-environment"
called "--user daemon-reload"
called "--user enable syncsave.service"
called "--user restart syncsave.service"
[ ! -e "$state" ] || fail "the install created the state folder"
"$bin" version | grep -q '^syncsave/' || fail "the installed Daemon does not run"
grep -Fxq 'ExecStart=%h/.local/bin/syncsave daemon' "$unit" || fail "unexpected ExecStart in the unit"
grep -Fxq 'Restart=always' "$unit" || fail "the unit lacks Restart=always"
grep -Fxq 'WantedBy=default.target' "$unit" || fail "the unit lacks WantedBy=default.target"
step "round 1: Daemon and unit installed, unit enabled and started"

# A second install replaces the binary in place and leaves no temporary file.
run install-1-again "$pkg/install-daemon.sh"
cmp -s "$pkg/syncsave" "$bin" || fail "the reinstalled Daemon differs from the archive's"
called "--user restart syncsave.service"
leftovers=$(find "$HOME/.local/bin" "$HOME/.config/systemd/user" -name '.syncsave*' | wc -l)
[ "$leftovers" -eq 0 ] || fail "the install left temporary files"
step "round 1: reinstall replaced the binary in place"

# --- systemd-analyze verify of the installed unit ---------------------------

# With --user, %h is resolved from HOME, so ExecStart names the installed
# binary. Whether --user verify runs at all on this runner is first tried on
# a unit that cannot fail; if it does not, the unit is verified by the
# system manager with %h replaced by HOME (same checks, same file).
mkdir "$work/probe"
cat >"$work/probe/syncsave-probe.service" <<'EOF'
[Unit]
Description=Probe of systemd-analyze --user verify

[Service]
ExecStart=/bin/true
EOF
if systemd-analyze --user verify --man=no "$work/probe/syncsave-probe.service" >"$work/probe.out" 2>&1; then
	if ! systemd-analyze --user verify --man=no "$unit"; then
		fail "systemd-analyze --user verify rejected the installed unit"
	fi
	step "systemd-analyze --user verify accepted the installed unit"
else
	echo "test-install: systemd-analyze --user verify cannot run on this runner:"
	cat "$work/probe.out"
	echo "test-install: verifying with the system manager, %h replaced by HOME"
	mkdir "$work/system-verify"
	sed "s|%h|$HOME|g" "$unit" >"$work/system-verify/syncsave.service"
	if ! systemd-analyze verify --man=no "$work/system-verify/syncsave.service"; then
		fail "systemd-analyze verify rejected the unit"
	fi
	step "systemd-analyze verify accepted the unit (system manager)"
fi

# --- A synchronised device ---------------------------------------------------

mkdir -p "$state/archives" "$saves"
printf '{"simulated":"state of a device that synchronised","bindings":1}\n' >"$state/state.json"
head -c 2048 /dev/urandom >"$state/archives/version-1.zip"
head -c 8192 /dev/urandom >"$saves/slot1.sav"
printf 'memory card\n' >"$saves/card.mcd"
snapshot "$state" >"$work/state.before"
snapshot "$saves" >"$work/saves.before"

# keeps_device NAME: the state folder and the save folder are unchanged.
keeps_device() {
	[ -d "$state" ] || fail "$1: the state folder was removed"
	[ -d "$saves" ] || fail "$1: the save folder was removed"
	snapshot "$state" >"$work/state.after"
	snapshot "$saves" >"$work/saves.after"
	cmp -s "$work/state.before" "$work/state.after" || {
		diff "$work/state.before" "$work/state.after" >&2 || true
		fail "$1: the state folder changed"
	}
	cmp -s "$work/saves.before" "$work/saves.after" || {
		diff "$work/saves.before" "$work/saves.after" >&2 || true
		fail "$1: the save folder changed"
	}
}

# --- Round 1: uninstall with a user manager --------------------------------

run uninstall-1 "$pkg/uninstall-daemon.sh"
[ ! -e "$bin" ] || fail "round 1: the Daemon is still at $bin"
[ ! -e "$unit" ] || fail "round 1: the unit is still at $unit"
called "--user disable --now syncsave.service"
called "--user daemon-reload"
keeps_device "round 1"
[ -d "$HOME/.local/bin" ] || fail "round 1: the uninstall removed ~/.local/bin"
[ -d "$HOME/.config/systemd/user" ] || fail "round 1: the uninstall removed the unit folder"
grep -Fq "$state" "$work/uninstall-1.out" || fail "round 1: the uninstall did not say it kept the state folder"
step "round 1: uninstall removed the Daemon and its unit, kept the state and the saves"

# --- Round 2: no user manager, XDG_CONFIG_HOME set --------------------------

export FAKE_SYSTEMCTL_DOWN=1
export XDG_CONFIG_HOME="$work/xdg-config"
unit2="$XDG_CONFIG_HOME/systemd/user/syncsave.service"

run install-2 "$pkg/install-daemon.sh"
[ -x "$bin" ] || fail "round 2: the Daemon is not installed"
[ -f "$unit2" ] || fail "round 2: the unit is not installed at $unit2"
[ ! -e "$unit" ] || fail "round 2: the unit went to ~/.config despite XDG_CONFIG_HOME"
called "--user show-environment"
if grep -Eq 'daemon-reload|enable|restart' "$FAKE_SYSTEMCTL_LOG"; then
	cat "$FAKE_SYSTEMCTL_LOG" >&2
	fail "round 2: systemctl was driven although no user manager answered"
fi
grep -Fq 'systemctl --user enable --now syncsave.service' "$work/install-2.out" ||
	fail "round 2: the install did not say how to start the Daemon"

run uninstall-2 "$pkg/uninstall-daemon.sh"
[ ! -e "$bin" ] || fail "round 2: the Daemon is still at $bin"
[ ! -e "$unit2" ] || fail "round 2: the unit is still at $unit2"
keeps_device "round 2"
step "round 2: install and uninstall without a user manager"

step "PASS"
