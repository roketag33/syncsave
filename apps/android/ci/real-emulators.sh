#!/usr/bin/env bash
# Fetches the emulators that players have, published by their authors, for
# MelonTest and RetroArchTest: never kept in the repository nor in an artifact,
# and refused when their content is not the one expected.
# Usage: real-emulators.sh <folder to fill> <API level of the emulator>
set -euo pipefail
mkdir -p "$1"

fetch() { # <name> <address> <SHA-256>
  curl -sSfL --retry 5 --retry-all-errors -o "$1" "$2"
  echo "$3  $1" | sha256sum -c -
}

fetch "$1/melonds.apk" \
  https://github.com/rafaelvcaetano/melonDS-android/releases/download/2.0.1/app-gitHub-prod-release.apk \
  646eb4564c71b0817ace6474e92c169da16630d58826c43e0fe648896311ec94
# It weighs 184 MB: once is enough.
if [ "$2" = 34 ]; then
  fetch "$1/retroarch.apk" \
    https://buildbot.libretro.com/stable/1.22.2/android/RetroArch_aarch64.apk \
    7bd5d208dfe93cc8e2ea6c04608948ce1a045980f160a58ca2d0993aa20ad213
fi
