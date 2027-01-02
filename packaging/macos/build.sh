#!/bin/sh
# Builds the application of macOS with its Daemon, for both chips, and the
# disk image players install it from and the Daemon updates it from.
#
#   PKG_VERSION=0.4.0 SERVICE_URL=https://... sh packaging/macos/build.sh OUT.dmg
#
# One file for Apple silicon and Intel: nobody has to know the chip of their
# Mac. The signature is "ad hoc" (signingIdentity "-" of tauri.macos.json):
# Apple silicon runs nothing without one, and macOS still asks the player to
# confirm the first opening. With a developer account of Apple, this identity
# and a notarization change here; see contracts/distribution/manifest.md.
# macOS only. Needs the two Rust targets and dmgbuild (requirements.txt).
set -eu

root=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd)
out=${1:?usage: build.sh OUT.dmg}
version=${PKG_VERSION:?set PKG_VERSION}
case $out in
/*) ;;
*) out="$(pwd)/$out" ;;
esac

cd "$root"
bin=apps/desktop/src-tauri/binaries
mkdir -p "$bin"
GOOS=darwin GOARCH=arm64 sh packaging/build-daemon.sh "$bin/syncsave-aarch64-apple-darwin" desktop
GOOS=darwin GOARCH=amd64 sh packaging/build-daemon.sh "$bin/syncsave-x86_64-apple-darwin" desktop
# Tauri compiles the shell once per chip, each with its own Daemon beside it.
lipo -create -output "$bin/syncsave-universal-apple-darwin" \
	"$bin/syncsave-aarch64-apple-darwin" "$bin/syncsave-x86_64-apple-darwin"

bundles=apps/desktop/src-tauri/target/universal-apple-darwin/release/bundle/macos
rm -rf "$bundles"
(cd apps/desktop && npx tauri build --target universal-apple-darwin --bundles app \
	--config "$root/packaging/macos/tauri.macos.json" --config "{\"version\":\"$version\"}")
app="$root/$bundles/SyncSave.app"

codesign --verify --deep --strict "$app"
for name in syncsave-desktop syncsave; do
	lipo "$app/Contents/MacOS/$name" -verify_arch arm64 x86_64
done
[ "$(plutil -extract CFBundleShortVersionString raw "$app/Contents/Info.plist")" = "$version" ]

rm -f "$out"
mkdir -p "$(dirname -- "$out")"
dmgbuild -s packaging/macos/dmg-settings.py -D app="$app" -D here="$root/packaging/macos" SyncSave "$out"
hdiutil verify -quiet "$out"
echo "macos: $(basename -- "$out") $version"
