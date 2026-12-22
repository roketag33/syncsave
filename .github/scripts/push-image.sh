#!/usr/bin/env bash
# Pushes images to GHCR, three attempts at most for each (story 4.8,
# E04-REQ-153): the registry of GitHub sometimes refuses a push that works a
# moment later.
#
#   .github/scripts/push-image.sh IMAGE [IMAGE...]
#
#   PUSH_RETRY_SECONDS   pause before the second attempt, doubled before the
#                        third (default 15)
set -euo pipefail

attempts=3
pause="${PUSH_RETRY_SECONDS:-15}"

[ "$#" -gt 0 ] || { echo "usage: push-image.sh IMAGE [IMAGE...]" >&2; exit 2; }
for image in "$@"; do
  wait="$pause"
  for ((attempt = 1; ; attempt++)); do
    if docker push "$image"; then break; fi
    if [ "$attempt" -ge "$attempts" ]; then
      echo "::error::$image was not pushed after $attempts attempts"
      exit 1
    fi
    echo "::warning::push of $image failed (attempt $attempt of $attempts), again in $wait s"
    sleep "$wait"
    wait=$((wait * 2))
  done
done
