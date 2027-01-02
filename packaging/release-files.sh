#!/bin/sh
# Checks the files of a release (story 4.8): exactly the six files players
# install, each with the version in its name (E04-REQ-130, E04-REQ-131) and
# inside (E04-REQ-127, E04-REQ-128), then writes files.txt beside them, one
# line per file: KIND TARGET NAME SIZE SHA256, the only list the signature
# and the public check read.
#
#   PKG_VERSION=0.1.0 SERVICE_URL=https://... sh packaging/release-files.sh DIR
#
# The ci runs it on the packages it built, and the release workflow again on
# the artifacts it takes over. Linux only: it runs the Daemons, the arm64
# one through qemu-aarch64-static.
set -eu

root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
dir=$(CDPATH='' cd -- "${1:?usage: release-files.sh DIR}" && pwd)
version=${PKG_VERSION:?set PKG_VERSION}

fail() {
	echo "::error::release-files: $*" >&2
	exit 1
}

setup="SyncSave-$version-x64-setup.exe"
appimage="SyncSave-$version-x86_64.AppImage"
daemon="syncsave-$version-linux-amd64"
decky="SyncSave-$version-decky.zip"
muos="SyncSave-$version-arm64.muxzip"
mac="SyncSave-$version-macos.dmg"

rm -f "$dir/files.txt"
# Names are compared as a whole: a file too many is refused too.
got=$(find "$dir" -mindepth 1 -maxdepth 1 -printf '%f\n' | LC_ALL=C sort)
want=$(printf '%s\n' "$setup" "$appimage" "$daemon" "$decky" "$muos" "$mac" | LC_ALL=C sort)
if [ "$got" != "$want" ]; then
	printf 'found:\n%s\nexpected:\n%s\n' "$got" "$want" >&2
	fail "the files are not the six files of version $version"
fi
for name in "$setup" "$appimage" "$daemon" "$decky" "$muos" "$mac"; do
	if [ ! -f "$dir/$name" ] || [ -L "$dir/$name" ] || [ ! -s "$dir/$name" ]; then
		fail "$name is not a regular file with content"
	fi
done

# Without a published key, each package embeds the test key of its own job,
# which checked it: nothing to compare with here.
if [ "$(jq '.keys | length' "$root/packaging/keys/distribution.json")" -eq 0 ]; then
	CHECK_KEYS=no
	export CHECK_KEYS
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

cp "$dir/$daemon" "$work/syncsave"
chmod 0755 "$work/syncsave"
sh "$root/packaging/check-daemon.sh" "$work/syncsave"

cp "$dir/$appimage" "$work/app.AppImage"
chmod 0755 "$work/app.AppImage"
(cd "$work" && ./app.AppImage --appimage-extract usr/bin/syncsave >/dev/null)
sh "$root/packaging/check-daemon.sh" "$work/squashfs-root/usr/bin/syncsave"

unzip -q "$dir/$decky" -d "$work/decky"
[ "$(jq -r .version "$work/decky/SyncSave/package.json")" = "$version" ] || fail "$decky holds another version"
chmod 0755 "$work/decky/SyncSave/bin/syncsave"
sh "$root/packaging/check-daemon.sh" "$work/decky/SyncSave/bin/syncsave"

unzip -q "$dir/$muos" -d "$work/muos"
file=$(find "$work/muos" -type f -name VERSION)
[ -n "$file" ] || fail "$muos has no VERSION"
[ "$(tr -d '\r\n' <"$file")" = "$version" ] || fail "$muos holds another version"
app=$(dirname -- "$file")
chmod 0755 "$app/syncsave"
sh "$root/packaging/check-daemon.sh" "$app/syncsave" qemu-aarch64-static
if [ -n "${SERVICE_URL:-}" ]; then
	grep -qxF "server=${SERVICE_URL%/}" "$app/syncsave.conf" || fail "$muos does not know the address of the Service"
fi

# The installer itself ran in the Windows job; here, its two magic bytes.
[ "$(head -c 2 "$dir/$setup")" = MZ ] || fail "$setup is not a Windows executable"

# The macOS jobs ran the application on both chips; here, the version of the
# disk image, and what its Daemon embeds: nothing runs it on Linux.
7z x -y "-o$work/mac" "$dir/$mac" >/dev/null 2>&1 || [ -d "$work/mac" ] || fail "$mac cannot be opened"
bundle=$(find "$work/mac" -type d -name SyncSave.app | head -n 1)
[ -n "$bundle" ] || fail "$mac has no application"
python3 - "$bundle/Contents/Info.plist" "$version" <<'PY' || fail "$mac holds another version"
import plistlib, sys
with open(sys.argv[1], "rb") as f:
    sys.exit(plistlib.load(f)["CFBundleShortVersionString"] != sys.argv[2])
PY
for text in "${SERVICE_URL:-}" $(jq -r '.keys[].public_key' "$root/packaging/keys/distribution.json" "$root/catalog/keys.json"); do
	[ -z "$text" ] || LC_ALL=C grep -aqF -- "$text" "$bundle/Contents/MacOS/syncsave" || fail "the Daemon of $mac lacks the address of the Service or a key"
done

entry() {
	printf '%s %s %s %s %s\n' "$1" "$2" "$3" "$(stat -c %s "$dir/$3")" "$(sha256sum "$dir/$3" | cut -d ' ' -f 1)"
}
{
	entry desktop windows-amd64 "$setup"
	entry desktop linux-amd64 "$appimage"
	entry desktop darwin-universal "$mac"
	entry daemon linux-amd64 "$daemon"
	entry decky linux-amd64 "$decky"
	entry muos linux-arm64 "$muos"
} >"$dir/files.txt"
cat "$dir/files.txt"
