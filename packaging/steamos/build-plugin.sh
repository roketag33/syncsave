#!/bin/sh
# Assembles the Decky plugin of SyncSave (story 5.1, E05-REQ-08) into a zip
# that the manual install of Decky Loader takes: one folder SyncSave/ with
# plugin.json, package.json, main.py, py_modules/, dist/index.js,
# bin/syncsave (linux/amd64) and bin/syncsave.service.
#
# Prerequisites, built by the CI before: apps/decky/dist/index.js
# (npm run build) and apps/decky/bin/syncsave
# (CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o apps/decky/bin/syncsave ./cmd/syncsave).
#
# Usage: sh packaging/steamos/build-plugin.sh [output.zip]
# (default: dist/syncsave-decky.zip at the root of the repository).
set -eu

root=$(cd "$(dirname "$0")/../.." && pwd)
decky="$root/apps/decky"
out=${1:-"$root/dist/syncsave-decky.zip"}
case $out in
/*) ;;
*) out="$(pwd)/$out" ;;
esac

fail() {
	echo "build-plugin: $*" >&2
	exit 1
}

for f in plugin.json package.json main.py dist/index.js bin/syncsave; do
	[ -f "$decky/$f" ] || fail "missing apps/decky/$f (build it first)"
done
[ -d "$decky/py_modules" ] || fail "missing apps/decky/py_modules"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
dir="$work/SyncSave"
mkdir -p "$dir/dist" "$dir/bin"
cp "$decky/plugin.json" "$decky/package.json" "$decky/main.py" "$dir/"
cp "$decky/dist/index.js" "$dir/dist/"
cp -R "$decky/py_modules" "$dir/"
find "$dir/py_modules" -name '__pycache__' -type d -prune -exec rm -rf {} +
cp "$decky/bin/syncsave" "$dir/bin/syncsave"
chmod 0755 "$dir/bin/syncsave"
cp "$root/packaging/steamos/syncsave.service" "$dir/bin/syncsave.service"

mkdir -p "$(dirname "$out")"
rm -f "$out"
(cd "$work" && zip -qr -X "$out" SyncSave)
echo "build-plugin: wrote $out"
