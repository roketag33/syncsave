#!/usr/bin/env bash
# Pushes images to GHCR, three attempts at most for each (story 4.8,
# E04-REQ-153): the registry of GitHub sometimes refuses a push that works a
# moment later. An attempt that sent a new layer does not count: GHCR may fail
# after each of them (2026-12-31), and the next attempt starts from there. Ten
# in all, whatever happens.
#
#   .github/scripts/push-image.sh IMAGE [IMAGE...]
#
#   PUSH_RETRY_SECONDS   pause before the second attempt, doubled before the
#                        third (default 15)
set -euo pipefail

attempts=3
total=10
log="$(mktemp)"
trap 'rm -f "$log"' EXIT
pause="${PUSH_RETRY_SECONDS:-15}"

[ "$#" -gt 0 ] || { echo "usage: push-image.sh IMAGE [IMAGE...]" >&2; exit 2; }
for image in "$@"; do
  wait="$pause"
  attempt=0
  for ((all = 1; ; all++)); do
    if docker push "$image" 2>&1 | tee "$log"; then break; fi
    if grep -q ': Pushed$' "$log" && [ "$all" -lt "$total" ]; then
      echo "::notice::push of $image was cut after a new layer (attempt $all), it goes on"
      sleep "$pause"
      continue
    fi
    attempt=$((attempt + 1))
    if [ "$attempt" -ge "$attempts" ] || [ "$all" -ge "$total" ]; then
      echo "::error::$image was not pushed after $all attempts"
      exit 1
    fi
    echo "::warning::push of $image failed (attempt $attempt of $attempts), again in $wait s"
    sleep "$wait"
    wait=$((wait * 2))
  done
done
