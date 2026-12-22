#!/usr/bin/env bash
# Finds the green ci whose packages a release takes over (story 4.8,
# E04-REQ-140 to E04-REQ-142). Refuses anything but the head of main, and a
# head whose last ci is not a success. Writes run_id=ID to GITHUB_OUTPUT.
#
#   GITHUB_REPOSITORY, GITHUB_REF, GITHUB_SHA, GITHUB_API_URL, GITHUB_OUTPUT
#                 set by GitHub Actions
#   GH_TOKEN      token that reads the contents and the runs
#   VERSION       version asked, X.Y.Z
#   APP_VERSION   version of the desktop application at this commit
set -euo pipefail

fail() { echo "::error::$*"; exit 1; }

# The value asked is shown only once it is known to be harmless.
[[ "$VERSION" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || fail "the version asked is not X.Y.Z"
[ "$VERSION" = "$APP_VERSION" ] || fail "version $VERSION asked, but the desktop application of this commit is $APP_VERSION"
[ "$GITHUB_REF" = refs/heads/main ] || fail "a release is only published from main"

api() {
  curl -fsS --retry 3 --max-time 60 -H "Accept: application/vnd.github+json" \
    -H @<(printf 'Authorization: Bearer %s' "$GH_TOKEN") "$GITHUB_API_URL/repos/$GITHUB_REPOSITORY/$1"
}

head="$(api git/ref/heads/main | jq -er .object.sha)" || fail "cannot read the head of main"
[ "$head" = "$GITHUB_SHA" ] || fail "main moved to $head since this run was started: start it again"

# A tag of this version on another commit: the version was released already.
tag="$(api "git/matching-refs/tags/v$VERSION" | jq -r --arg ref "refs/tags/v$VERSION" '[.[] | select(.ref == $ref) | .object.sha][0] // ""')" ||
  fail "cannot read the tags"
if [ -n "$tag" ] && [ "$tag" != "$GITHUB_SHA" ]; then
  fail "v$VERSION is already the tag of another commit: raise the version"
fi

# Only a run started by a push on main of this very repository counts: a
# pull request, of a fork above all, never yields a package to publish.
run="$(api "actions/workflows/ci.yml/runs?head_sha=$GITHUB_SHA&branch=main&event=push&per_page=50" | jq -c \
  --arg sha "$GITHUB_SHA" --arg repo "$GITHUB_REPOSITORY" '
  [.workflow_runs[] | select(.head_sha == $sha and .head_branch == "main" and .event == "push"
    and .head_repository.full_name == $repo)] | max_by(.run_number) // {}')" || fail "cannot read the runs of ci"
status="$(jq -r '.status // "absent"' <<<"$run")"
conclusion="$(jq -r '.conclusion // ""' <<<"$run")"
if [ "$status" != completed ] || [ "$conclusion" != success ]; then
  fail "the ci of $GITHUB_SHA is not green ($status${conclusion:+, $conclusion}): nothing is published"
fi
id="$(jq -er '.id | numbers' <<<"$run")"
echo "version $VERSION, commit $GITHUB_SHA, green ci run $id"
echo "run_id=$id" >>"$GITHUB_OUTPUT"
