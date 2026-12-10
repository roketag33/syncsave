#!/bin/sh
# Checks the systemd user unit of the Steam Deck (story 5.1, E05-REQ-01 to
# E05-REQ-03): the lines the story requires, then systemd-analyze verify,
# as packaging/linux/test-install.sh does. With --user, %h is resolved
# from HOME; when --user verify cannot run on this runner (tried first on
# a unit that cannot fail), the unit is verified by the system manager
# with %h replaced by a temporary HOME holding the binary.
#
# Usage: sh packaging/steamos/test-unit.sh
set -eu

root=$(cd "$(dirname "$0")/../.." && pwd)
src="$root/packaging/steamos/syncsave.service"

fail() {
	echo "test-unit: FAIL: $*" >&2
	exit 1
}
step() { echo "test-unit: ok: $*"; }

for line in 'Type=simple' 'ExecStart=%h/.local/bin/syncsave daemon' 'Restart=on-failure' \
	'RestartSec=5' 'WantedBy=default.target'; do
	grep -qx "$line" "$src" || fail "the unit lacks the line $line"
done
grep -q '^User=' "$src" && fail "a user unit names no User="
step "the unit holds the required lines"

command -v systemd-analyze >/dev/null 2>&1 || fail "systemd-analyze is not installed"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export HOME="$work/home"
mkdir -p "$HOME/.local/bin" "$HOME/.config/systemd/user"
# ExecStart must name an executable file for verify.
printf '#!/bin/sh\nexit 0\n' >"$HOME/.local/bin/syncsave"
chmod 0755 "$HOME/.local/bin/syncsave"
unit="$HOME/.config/systemd/user/syncsave.service"
cp "$src" "$unit"

mkdir "$work/probe"
cat >"$work/probe/syncsave-probe.service" <<'EOF'
[Unit]
Description=Probe of systemd-analyze --user verify

[Service]
ExecStart=/bin/true
EOF
if systemd-analyze --user verify --man=no "$work/probe/syncsave-probe.service" >"$work/probe.out" 2>&1; then
	systemd-analyze --user verify --man=no "$unit" || fail "systemd-analyze --user verify rejected the unit"
	step "systemd-analyze --user verify accepted the unit"
else
	echo "test-unit: systemd-analyze --user verify cannot run on this runner:"
	cat "$work/probe.out"
	echo "test-unit: verifying with the system manager, %h replaced by HOME"
	mkdir "$work/system-verify"
	sed "s|%h|$HOME|g" "$unit" >"$work/system-verify/syncsave.service"
	systemd-analyze verify --man=no "$work/system-verify/syncsave.service" || fail "systemd-analyze verify rejected the unit"
	step "systemd-analyze verify accepted the unit (system manager)"
fi
