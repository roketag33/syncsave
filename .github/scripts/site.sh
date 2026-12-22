# shellcheck shell=bash
# Reads the public site of SyncSave from a script of release.yml (sourced).
# The runner of roketlab reads it by its public name, as deploy.yml does.
#
#   SITE_URL        https:// address of the Service
#   CHECK_RESOLVE   IPv4 address where Traefik answers when the router of
#                   roketlab does not loop the public address back; empty
#                   uses the public DNS (variable SYNCSAVE_CHECK_RESOLVE)
#   CHECK_HTTP=1    accepts plain HTTP on 127.0.0.1 (tests)

fail() { echo "::error::$*"; exit 1; }

site_options=()
case "${SITE_URL:-}" in
https://?*)
  site_options=(--proto '=https')
  if [ -n "${CHECK_RESOLVE:-}" ]; then
    site_host="${SITE_URL#https://}"
    site_host="${site_host%%/*}"
    site_options+=(--resolve "$site_host:443:$CHECK_RESOLVE")
  fi
  ;;
http://127.0.0.1:*)
  [ "${CHECK_HTTP:-}" = 1 ] || fail "SITE_URL must be https://"
  site_options=(--proto '=http')
  ;;
*) fail "SITE_URL must be https://" ;;
esac

# site_get ROUTE FILE [curl options]: a route of /v1/releases into FILE.
site_get() {
  local route="$1" file="$2"
  shift 2
  curl -sS --max-time 900 --retry 2 "${site_options[@]}" "$@" -o "$file" "${SITE_URL%/}/v1/releases/$route"
}
