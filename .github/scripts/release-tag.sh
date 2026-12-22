#!/usr/bin/env bash
# Puts the tag vX.Y.Z on the commit the packages were built from (story 4.8,
# E04-REQ-148), once the public check passed. The tag already there on this
# commit is fine (E04-REQ-150); on another one, it fails and stays.
#
#   GITHUB_REPOSITORY, GITHUB_SHA, GITHUB_API_URL   set by GitHub Actions
#   GH_TOKEN   token that writes the contents
#   VERSION    X.Y.Z
set -euo pipefail

fail() { echo "::error::$*"; exit 1; }
[[ "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail "the version is not X.Y.Z"
tag="v$VERSION"

api() {
  curl -fsS --max-time 60 -H "Accept: application/vnd.github+json" \
    -H @<(printf 'Authorization: Bearer %s' "$GH_TOKEN") "$@"
}
base="$GITHUB_API_URL/repos/$GITHUB_REPOSITORY/git"
current="$(api "$base/matching-refs/tags/$tag" | jq -r --arg ref "refs/tags/$tag" '[.[] | select(.ref == $ref) | .object.sha][0] // ""')" ||
  fail "cannot read the tags"
if [ "$current" = "$GITHUB_SHA" ]; then
  echo "$tag is already on $GITHUB_SHA"
  exit 0
fi
[ -z "$current" ] || fail "$tag is already the tag of $current"
jq -n --arg ref "refs/tags/$tag" --arg sha "$GITHUB_SHA" '{ref: $ref, sha: $sha}' |
  api -X POST --data-binary @- "$base/refs" >/dev/null || fail "$tag was not created"
echo "$tag put on $GITHUB_SHA"
