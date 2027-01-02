#!/bin/sh
# Tools of packaging/macos/build.sh on a machine of the CI: the two targets of
# Rust, and dmgbuild by the hashes of requirements.txt, in its own environment.
#   image   dmgbuild only, for sign.sh, which compiles nothing
set -eu

root=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd)
[ "${1:-}" = image ] || (cd "$root/apps/desktop/src-tauri" && rustup target add aarch64-apple-darwin x86_64-apple-darwin)
venv="$RUNNER_TEMP/dmg-tools"
python3 -m venv "$venv"
"$venv/bin/pip" install --quiet --disable-pip-version-check --require-hashes --only-binary :all: -r "$root/packaging/macos/requirements.txt"
echo "$venv/bin" >>"$GITHUB_PATH"
