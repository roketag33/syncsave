#!/bin/sh
# Chooses the distribution keys the packages of this run embed (story 4.8),
# before anything is built:
#
#   sh packaging/keys/ci-keys.sh             the keys of the repository when
#       it lists any (E04-REQ-125), else a test key whose private half is
#       deleted at once (E04-REQ-126): such packages can never be updated
#   sh packaging/keys/ci-keys.sh --test-key FILE   always a test key, its
#       private half kept in FILE, outside the repository: for the update
#       test only (packaging/updatetest), which signs its own releases
#
# A test key replaces packaging/keys/distribution.json in this checkout
# only. No private key is printed.
set -eu

root=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd)
cd "$root"
list=packaging/keys/distribution.json

private=''
case ${1:-} in
'') ;;
--test-key) private=${2:?usage: ci-keys.sh --test-key FILE} ;;
*)
	echo "usage: ci-keys.sh [--test-key FILE]" >&2
	exit 2
	;;
esac

ids() {
	node -p "JSON.parse(require('fs').readFileSync('$list', 'utf8')).keys.map((k) => k.key_id).join(' ')" | tr -d '\r'
}

if [ -z "$private" ]; then
	listed=$(ids)
	if [ -n "$listed" ]; then
		echo "distribution keys of the repository: $listed"
		exit 0
	fi
fi

work=''
trap 'if [ -n "$work" ]; then rm -rf "$work"; fi' EXIT
if [ -z "$private" ]; then
	work=$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/keys.XXXXXX")
	private="$work/test.pem"
fi
out=$(go run ./cmd/release-tool keygen --out "$private" | tr -d '\r')
if [ -n "$work" ]; then
	rm -f "$private"
fi
entry=$(printf '%s\n' "$out" | grep -m 1 '^{' || true)
if [ -z "$entry" ]; then
	echo "::error::release-tool keygen printed no key entry" >&2
	exit 1
fi
printf '{\n  "format": "syncsave-release-keys-v1",\n  "keys": [\n    %s\n  ]\n}\n' "$entry" >"$list"
echo "test distribution key, for this run only: $(ids)"
