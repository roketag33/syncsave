#!/usr/bin/env bash
# Checks the published version as players get it (story 4.8, E04-REQ-147,
# E04-REQ-149): downloads the manifest then every file it names from the
# public address, checks the signature, the sizes and the SHA-256 with the
# keys of this checkout, then compares with the files that were released.
#
#   .github/scripts/release-public-check.sh FILES_TXT
#
#   SITE_URL       https:// address of the Service
#   VERSION        version that must be served
#   RELEASE_TOOL   release-tool built from this checkout
#   CHECK_HTTP=1   accepts plain HTTP on 127.0.0.1 (tests)
#   CHECK_TRIES    attempts at the manifest, 5 s apart (default 6)
set -euo pipefail

list="${1:?usage: release-public-check.sh FILES_TXT}"
fail() { echo "::error::$*"; exit 1; }

case "$SITE_URL" in
https://?*) proto='=https' ;;
http://127.0.0.1:*)
  [ "${CHECK_HTTP:-}" = 1 ] || fail "SITE_URL must be https://"
  proto='=http'
  ;;
*) fail "SITE_URL must be https://" ;;
esac
get() {
  curl -fsS --proto "$proto" --max-time 600 --retry 2 -o "$2" "${SITE_URL%/}/v1/releases/$1"
}

dir="$(mktemp -d)"
trap 'rm -rf "$dir"' EXIT
tries="${CHECK_TRIES:-6}"
served=''
for ((i = 1; i <= tries; i++)); do
  if get manifest "$dir/manifest.json"; then
    served="$(jq -r '.manifest | @base64d | fromjson | .version' "$dir/manifest.json" 2>/dev/null || true)"
    if [ "$served" = "$VERSION" ]; then break; fi
  fi
  if [ "$i" -lt "$tries" ]; then sleep 5; fi
done
[ "$served" = "$VERSION" ] || fail "$SITE_URL does not serve version $VERSION"

# Nothing of the manifest is trusted yet: a name is only used once it is
# known to be a plain file name (contracts/distribution/manifest.md).
while IFS= read -r name; do
  [[ "$name" =~ ^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$ ]] && [ "$name" != manifest.json ] || fail "the manifest served names a file wrongly"
  get "files/$name" "$dir/$name" || fail "$name is not served"
done < <(jq -r '.manifest | @base64d | fromjson | .files[].name' "$dir/manifest.json")

verified="$("$RELEASE_TOOL" verify --dir "$dir")" || fail "the version served by $SITE_URL does not check: no tag"
printf '%s\n' "$verified"
grep -qxF "version: $VERSION" <<<"$verified" || fail "another version is served"
if [ "$(sed -n 's/^file: //p' <<<"$verified" | LC_ALL=C sort)" != "$(LC_ALL=C sort "$list")" ]; then
  fail "the files served are not the files of the ci"
fi
echo "version $VERSION is served whole by $SITE_URL"
