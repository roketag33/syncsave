#!/usr/bin/env bash
# Builds the APK of the version of the repository, for the consoles, without a
# signature (story 10.7): only release.yml holds the Android key.
#
#   SERVICE_URL=https://... ANDROID_NDK_HOME=... packaging/android/build.sh OUT.apk
#
# The version code follows the version, so that Android refuses an older one
# too: 1.2.3 gives 1002003.
set -euo pipefail

out="$(realpath -m "${1:?usage: build.sh OUT.apk}")"
cd "$(dirname "$0")/../.."
version="$(node packaging/version.mjs)"
IFS=. read -r major minor patch <<<"$version"
if ((minor > 999 || patch > 999 || major > 2000)); then
  echo "::error::version $version has no version code"
  exit 1
fi
code=$((major * 1000000 + minor * 1000 + patch))
url="$(sh packaging/service-url.sh)"
info=github.com/roketag33/syncsave/internal/buildinfo
go install golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind
mkdir -p apps/android/libs/app
PATH="$(go env GOPATH)/bin:$PATH" gomobile bind -trimpath \
  -ldflags "-s -w -X $info.Version=$version -X $info.BuildDate=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  -target=android/arm64 -androidapi 30 -javapkg=app.syncsave.core \
  -o apps/android/libs/app/syncsave.aar ./mobile
# The module saf only reads the classes of the Core.
cp apps/android/libs/app/syncsave.aar apps/android/libs/syncsave.aar
(cd apps/android && gradle --no-daemon --warning-mode all -PserviceUrl="$url" -PversionCode="$code" -PversionName="$version" :app:assembleRelease)
mkdir -p "$(dirname "$out")"
cp apps/android/app/build/outputs/apk/release/app-release-unsigned.apk "$out"
echo "version $version, version code $code: $(stat -c %s "$out") bytes"
