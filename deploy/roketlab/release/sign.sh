#!/bin/sh
# Signs a release (story 4.8): the only step that reads the private
# distribution key. Everything before and after it works on public files.
#
#   sign.sh KEY_FILE VERSION FILES_DIR OUT
#
# FILES_DIR holds the files of the release and files.txt, the list written
# by packaging/release-files.sh (KIND TARGET NAME SIZE SHA256). OUT, absent
# or empty, receives a copy of the files and manifest.json. release-tool
# refuses a key of the catalogue (E04-REQ-29); its check afterwards uses the
# keys of the repository it was built from, so that a key no installed
# client trusts signs nothing that goes further (E04-REQ-144).
#
# The key is given by file only: it is never an argument, a variable nor a
# line of a log (E04-REQ-151).
set -eu

fail() {
	echo "sign: $*" >&2
	exit 1
}

[ "$#" -eq 4 ] || fail "usage: sign.sh KEY_FILE VERSION FILES_DIR OUT"
key=$1
version=$2
files=$3
out=$4
[ -f "$files/files.txt" ] || fail "no files.txt in $files"

set --
while read -r kind target name size sum; do
	[ "$(sha256sum "$files/$name" | cut -d ' ' -f 1)" = "$sum" ] || fail "$name is not the file of files.txt"
	[ "$(wc -c <"$files/$name")" -eq "$size" ] || fail "$name has not the size of files.txt"
	set -- "$@" --file "$kind:$target:$files/$name"
done <"$files/files.txt"
[ "$#" -gt 0 ] || fail "files.txt names no file"

release-tool sign --key "$key" --version "$version" --out "$out" "$@"
if ! release-tool verify --dir "$out" >/dev/null; then
	rm -rf "$out"
	fail "the signature does not check with the keys of the repository: list the public key in packaging/keys/distribution.json, and publish a build that embeds it"
fi
