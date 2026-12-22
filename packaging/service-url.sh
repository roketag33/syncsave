#!/bin/sh
# Prints the address of the Service the desktop Daemon is built with
# (story 4.5, buildinfo.ServiceURL), read from SERVICE_URL (the repository
# variable SYNCSAVE_SERVICE_URL). Empty when the variable is not set: the
# build goes on, with a warning, and the setup then answers
# invalid_server_url. Anything else must be one https:// address without a
# space nor a quote, so that it cannot break or extend the -ldflags of the
# build; the Daemon checks it again before use (ValidateServerURL).
#
#   sh packaging/service-url.sh           check $SERVICE_URL and print it
#   sh packaging/service-url.sh --test    self-test of the rules
set -eu

check() {
	case "$1" in
	"") return 0 ;;
	*[[:space:]\'\"\\\`\$]*) return 1 ;;
	https://?*) return 0 ;;
	*) return 1 ;;
	esac
}

if [ "${1:-}" = "--test" ]; then
	for ok in "" "https://sync.example.test" "https://sync.example.test:8443/base"; do
		check "$ok" || { echo "refused: '$ok'" >&2; exit 1; }
	done
	# shellcheck disable=SC2016 # the dollar sign is the character refused
	for bad in "http://sync.example.test" "https://" "sync.example.test" "https://a b" "https://a\"" "https://a' -X x=y" 'https://$(id)' "ftp://x"; do
		if check "$bad"; then echo "accepted: '$bad'" >&2; exit 1; fi
	done
	echo "service-url: rules ok"
	exit 0
fi

url="${SERVICE_URL:-}"
if ! check "$url"; then
	echo "::error::SYNCSAVE_SERVICE_URL must be one https:// address, without a space nor a quote" >&2
	exit 1
fi
if [ -z "$url" ]; then
	echo "::warning::SYNCSAVE_SERVICE_URL is not set: this build knows no Service by default, the setup will answer invalid_server_url" >&2
fi
printf '%s' "$url"
