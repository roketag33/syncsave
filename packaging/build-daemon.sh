#!/bin/sh
# Builds a Daemon as every package ships it (story 4.8): static, with the
# version of the packages and the address of the Service, so that no player
# ever sets either (E04-REQ-127, E04-REQ-129).
#
#   GOOS=linux GOARCH=amd64 PKG_VERSION=0.1.0 SERVICE_URL=https://... \
#     sh packaging/build-daemon.sh OUT [desktop]
#
# The second argument is buildinfo.Packaging: "desktop" for the Daemon inside
# the installer of the application, nothing for the others. The distribution
# keys are those of packaging/keys/distribution.json at this moment
# (packaging/keys/ci-keys.sh).
set -eu

root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
out=${1:?usage: build-daemon.sh OUT [desktop]}
packaging=${2:-}
version=${PKG_VERSION:?set PKG_VERSION (node packaging/version.mjs)}

case $out in
/* | [A-Za-z]:*) ;;
*) out="$(pwd)/$out" ;;
esac
case $packaging in
'' | desktop) ;;
*)
	echo "build-daemon: unknown packaging '$packaging'" >&2
	exit 1
	;;
esac
case $version in
'' | *[!0-9.]*)
	echo "build-daemon: '$version' is not X.Y.Z" >&2
	exit 1
	;;
esac
# One https:// address without a space nor a quote: it cannot extend -ldflags.
service_url=$(sh "$root/packaging/service-url.sh")

info=github.com/roketag33/syncsave/internal/buildinfo
flags="-X $info.Version=$version -X $info.ServiceURL=$service_url"
if [ -n "$packaging" ]; then
	flags="$flags -X $info.Packaging=$packaging"
fi
mkdir -p "$(dirname -- "$out")"
cd "$root"
CGO_ENABLED=0 go build -trimpath -ldflags "$flags" -o "$out" ./cmd/syncsave
echo "build-daemon: ${GOOS:-host}/${GOARCH:-host} $version${packaging:+ ($packaging)}: $(basename -- "$out")"
