#!/bin/sh
# Checks a Daemon taken out of a package (story 4.8): its version is the one
# of the packages (E04-REQ-127, E04-REQ-128), it knows the address of the
# Service (E04-REQ-129), and it embeds exactly the distribution, catalogue
# and licence keys of this checkout (E04-REQ-35, E04-REQ-125, E04-REQ-126).
#
#   PKG_VERSION=0.1.0 SERVICE_URL=https://... sh packaging/check-daemon.sh BINARY [EMULATOR]
#
# CHECK_KEYS=no skips the keys: packages of a run without a published key
# embed a test key that only their own job knew.
# EMULATOR runs a binary of another architecture (qemu-aarch64-static).
set -eu

root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
bin=${1:?usage: check-daemon.sh BINARY [EMULATOR]}
emulator=${2:-}
version=${PKG_VERSION:?set PKG_VERSION}

fail() {
	echo "::error::check-daemon: $(basename -- "$bin"): $*" >&2
	exit 1
}

run() {
	if [ -n "$emulator" ]; then
		"$emulator" "$bin" "$@"
	else
		"$bin" "$@"
	fi | tr -d '\r'
}

says=$(run version)
case $says in
"syncsave/$version ("*) ;;
*) fail "says '$says', want version $version" ;;
esac

service_url=$(sh "$root/packaging/service-url.sh")
if [ -n "$service_url" ]; then
	LC_ALL=C grep -aqF -- "$service_url" "$bin" || fail "does not know the address of the Service"
fi

if [ "${CHECK_KEYS:-yes}" = no ]; then
	echo "check-daemon: $(basename -- "$bin"): $says, address as expected"
	exit 0
fi

keys=$(run update keys)
# check NAME FILE: the ids printed on the line NAME are those listed in FILE.
check() {
	got=$(printf '%s\n' "$keys" | sed -n "s/^$1: //p" | tr ' ' '\n' | LC_ALL=C sort | tr '\n' ' ')
	want=$(cd "$root" && node -p "const k = JSON.parse(require('fs').readFileSync('$2', 'utf8')).keys.map((k) => k.key_id); (k.length ? k : ['none']).join('\n')" |
		tr -d '\r' | LC_ALL=C sort | tr '\n' ' ')
	[ "$got" = "$want" ] || fail "$1 keys are '$got', want '$want' from $2"
}
check distribution packaging/keys/distribution.json
check catalogue catalog/keys.json
check licence internal/core/licence/keys.json

echo "check-daemon: $(basename -- "$bin"): $says, address and keys as expected"
