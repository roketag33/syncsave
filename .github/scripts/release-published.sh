#!/usr/bin/env bash
# Decides, before anyone is asked to approve a signature, whether a version
# may follow the one the Service publishes (story 4.8, E04-REQ-143,
# E04-REQ-150): a newer version, or the same one with the same files. The
# container of roketlab decides again, on the volume itself (place.sh).
#
#   .github/scripts/release-published.sh FILES_TXT
#
#   SITE_URL, CHECK_RESOLVE, CHECK_HTTP   see release-public-check.sh
#   VERSION                               X.Y.Z
set -euo pipefail

list="${1:?usage: release-published.sh FILES_TXT}"
# shellcheck source=.github/scripts/site.sh
. "$(dirname "$0")/site.sh"

answer="$(mktemp)"
trap 'rm -f "$answer"' EXIT
code="$(site_get manifest "$answer" -w '%{http_code}')" || fail "$SITE_URL does not answer"
case "$code" in
200) ;;
404)
  # Only the Service says so: a wrong address or a proxy answers otherwise.
  [ "$(jq -r '.code // ""' "$answer" 2>/dev/null)" = release_not_found ] || fail "$SITE_URL answers 404, but not as the Service"
  echo "nothing is published yet"
  exit 0
  ;;
*) fail "$SITE_URL answers $code" ;;
esac

old="$(jq -cer '.manifest | @base64d | fromjson' "$answer")" || fail "the published manifest cannot be read"
order="$(jq -r --arg new "$VERSION" '
  def v: split(".") | map(tonumber);
  if ($new | v) > (.version | v) then "newer" elif ($new | v) == (.version | v) then "same" else "older" end' <<<"$old")" ||
  fail "the published version cannot be compared"
published="$(jq -r '.version | gsub("[^0-9.]"; "?")' <<<"$old")"
case "$order" in
newer) echo "$published is published, $VERSION may replace it" ;;
same)
  # The Android application is signed later, by a key nobody holds here: the
  # container of roketlab compares it too.
  if [ "$(jq -r '.files[] | select(.kind != "android") | [.kind, .target, .name, .size, .sha256] | map(tostring) | join(" ")' <<<"$old" | LC_ALL=C sort)" != "$(LC_ALL=C sort "$list")" ]; then
    fail "$VERSION is already published with other files: raise the version"
  fi
  echo "$VERSION is already published with the same files: the publication is taken up again"
  ;;
*) fail "$VERSION is older than $published, which is published" ;;
esac
