#!/usr/bin/env bash
# Runs one throwaway container on roketlab through the API of Portainer
# (story 4.8, E04-REQ-145), from the self-hosted runner, which has no Docker
# socket. The container has no network, a read-only root, no capability,
# declared CPU and memory limits (INV-12); it is removed at the end, after a
# failure too, with its image.
#
#   .github/scripts/portainer-run.sh IMAGE@sha256:DIGEST
#
#   PORTAINER_URL, PORTAINER_API_KEY, PORTAINER_ENDPOINT_ID, PORTAINER_INSECURE_TLS
#                       as in deploy.yml
#   RELEASES_VOLUME     Docker volume of the releases (default syncsave-releases)
#   POLL_SECONDS        pause between two looks at the container (default 2)
#
# Exit code 0 only when the container exited with 0.
set -euo pipefail

name=syncsave-release
image="${1:?usage: portainer-run.sh IMAGE@sha256:DIGEST}"
volume="${RELEASES_VOLUME:-syncsave-releases}"
poll="${POLL_SECONDS:-2}"

fail() { echo "::error::$*"; exit 1; }

# A digest names one image, whatever happens to the tags meanwhile.
[[ "$image" =~ ^[a-z0-9./_:-]+@sha256:[0-9a-f]{64}$ ]] || fail "the image must be named by its digest"
[[ "$PORTAINER_ENDPOINT_ID" =~ ^[0-9]+$ ]] || fail "PORTAINER_ENDPOINT_ID is not a number"

tls=()
if [ "${PORTAINER_INSECURE_TLS:-}" = "true" ]; then tls=(--insecure); fi
api() {
  curl -fsS --max-time 900 "${tls[@]}" -H @<(printf 'X-API-Key: %s' "$PORTAINER_API_KEY") "$@"
}
docker_api="$PORTAINER_URL/api/endpoints/$PORTAINER_ENDPOINT_ID/docker"

# What a run cut short left behind.
remove() { api -X DELETE "$docker_api/containers/$1?force=true&v=true" >/dev/null 2>&1 || true; }

image_id=''
cleanup() {
  remove "$name"
  if [ -n "$image_id" ]; then
    api -X DELETE "$docker_api/images/$image_id?force=true" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT
remove "$name"

# Portainer reads the private registry with the credentials it keeps.
# The list of the environment serves a user who is not an administrator.
registries="$(api "$PORTAINER_URL/api/registries" 2>/dev/null)" ||
  registries="$(api "$PORTAINER_URL/api/endpoints/$PORTAINER_ENDPOINT_ID/registries")" || fail "Portainer does not list its registries"
registry="$(jq -r '[.[] | select((.URL | test("^(https://)?ghcr\\.io/?$")) and .Authentication) | .Id][0] // ""' <<<"$registries")"
[ -n "$registry" ] || fail "Portainer knows no registry ghcr.io with authentication"
auth="$(printf '{"registryId":%d}' "$registry" | base64 -w 0)"
repository="${image%@*}"
digest="${image#*@}"
pulled="$(api -X POST -H "X-Registry-Auth: $auth" --get --data-urlencode "fromImage=$repository" --data-urlencode "tag=$digest" \
  "$docker_api/images/create")" || fail "Portainer refused to pull $image"
# Docker answers 200, then writes the failure of a pull in the stream.
if error="$(jq -rs '[.[] | .error // empty][0] // empty' <<<"$pulled")" && [ -n "$error" ]; then
  fail "the image was not pulled: $error"
fi

body="$(jq -n --arg image "$image" --arg volume "$volume" '{
  Image: $image,
  User: "0:0",
  Tty: true,
  NetworkDisabled: true,
  Labels: {"app.syncsave.role": "release"},
  HostConfig: {
    NetworkMode: "none",
    ReadonlyRootfs: true,
    CapDrop: ["ALL"],
    SecurityOpt: ["no-new-privileges"],
    NanoCpus: 200000000,
    Memory: 268435456,
    MemorySwap: 268435456,
    PidsLimit: 64,
    RestartPolicy: {Name: "no"},
    Tmpfs: {"/tmp": "size=1m"},
    Mounts: [{Type: "volume", Source: $volume, Target: "/releases"}],
    LogConfig: {Type: "json-file", Config: {"max-size": "1m", "max-file": "1"}}
  }
}')"
id="$(api -X POST -H 'Content-Type: application/json' --data-binary @- "$docker_api/containers/create?name=$name" <<<"$body" | jq -er .Id)" ||
  fail "the container was not created"
image_id="$(api "$docker_api/containers/$id/json" | jq -r '.Image // "" | select(test("^sha256:[0-9a-f]{64}$"))')" || true
api -X POST "$docker_api/containers/$id/start" >/dev/null || fail "the container did not start"

code=''
for _ in $(seq 1 300); do
  state="$(api "$docker_api/containers/$id/json")" || state='{}'
  if [ "$(jq -r '.State.Status // ""' <<<"$state")" = exited ]; then
    code="$(jq -r '.State.ExitCode' <<<"$state")"
    break
  fi
  sleep "$poll"
done
echo "--- output of the container"
# Printed as text: no line of it is a command for GitHub Actions.
api "$docker_api/containers/$id/logs?stdout=true&stderr=true" | tr -d '\r' | sed 's/^/  /' || true
echo "---"
[ -n "$code" ] || fail "the container did not finish in time"
[ "$code" = 0 ] || fail "the container failed (exit code $code)"
