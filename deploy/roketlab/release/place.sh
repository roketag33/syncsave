#!/bin/sh
# Puts a signed release in the volume the Service serves (story 4.8), inside
# the throwaway container of release.yml. The volume of the Service itself
# stays read-only.
#
#   place.sh [SIGNED_DIR]      (default /incoming)
#
#   RELEASES_DIR   the volume (default /releases)
#
# - The signature and every file are checked first, with the distribution
#   keys of the repository this image was built from (E04-REQ-144).
# - A version that is not newer than the published one is refused
#   (E04-REQ-143, INV-16), except the same version with the same files: the
#   placement is then completed, and the workflow goes on (E04-REQ-150).
# - The files come first, each complete under a temporary name then renamed;
#   manifest.json comes last, by a rename; the files of the older version go
#   after. Cut at any point, the served manifest names only files that are
#   there, whole (E04-REQ-146). Running it again finishes the work.
set -eu
umask 022

src=${1:-/incoming}
dst=${RELEASES_DIR:-/releases}
tmp_prefix=.incoming-

fail() {
	echo "place: $*" >&2
	exit 1
}

# payload FILE: the manifest inside an envelope, JSON.
payload() { jq -er '.manifest | @base64d | fromjson' "$1"; }

[ -d "$dst" ] || fail "$dst is not mounted"
release-tool verify --dir "$src" || fail "the release is refused: nothing was changed"
new=$(payload "$src/manifest.json") || fail "the manifest cannot be read"
version=$(jq -er .version <<EOT
$new
EOT
)

# The version is in every name: a file never takes the place of another
# version's file.
jq -er '.files[] | [.name, .size, .sha256] | @tsv' >/tmp/files.tsv <<EOT
$new
EOT
while IFS="$(printf '\t')" read -r name _ _; do
	case $name in
	*"-$version-"*) ;;
	*) fail "$name does not carry version $version: nothing was changed" ;;
	esac
done </tmp/files.tsv

if [ -e "$dst/manifest.json" ]; then
	old=$(payload "$dst/manifest.json") || fail "the published manifest cannot be read: nothing was changed"
	order=$(jq -nr --argjson new "$new" --argjson old "$old" '
		def v: .version | split(".") | map(tonumber);
		if ($new | v) > ($old | v) then "newer"
		elif $new == $old then "same"
		elif ($new | v) == ($old | v) then "changed"
		else "older" end') || fail "the versions cannot be compared: nothing was changed"
	published=$(printf '%s' "$old" | jq -r .version)
	case $order in
	newer) echo "place: $published is published, $version replaces it" ;;
	same) echo "place: $version is already published with the same files" ;;
	changed) fail "$version is already published with other files: raise the version; nothing was changed" ;;
	*) fail "$version is older than $published, which is published: nothing was changed" ;;
	esac
else
	echo "place: nothing is published yet"
fi

# whole NAME SIZE SHA256: the volume holds this file, complete.
whole() {
	[ -f "$dst/$1" ] && [ "$(wc -c <"$dst/$1")" -eq "$2" ] &&
		[ "$(sha256sum "$dst/$1" | cut -d ' ' -f 1)" = "$3" ]
}

# What a run cut short left behind.
rm -f "$dst/$tmp_prefix"*
while IFS="$(printf '\t')" read -r name size sum; do
	if ! whole "$name" "$size" "$sum"; then
		cp "$src/$name" "$dst/$tmp_prefix$name"
		chmod 0644 "$dst/$tmp_prefix$name"
		sync
		mv -f "$dst/$tmp_prefix$name" "$dst/$name"
	fi
	whole "$name" "$size" "$sum" || fail "$name was not written whole: the published version is unchanged"
done </tmp/files.tsv

if ! cmp -s "$src/manifest.json" "$dst/manifest.json"; then
	cp "$src/manifest.json" "$dst/${tmp_prefix}manifest"
	chmod 0644 "$dst/${tmp_prefix}manifest"
	sync
	mv -f "$dst/${tmp_prefix}manifest" "$dst/manifest.json"
	sync
fi

# The files of the older version, which no manifest names any more.
for path in "$dst"/*; do
	name=${path##*/}
	if [ "$name" != manifest.json ] && ! cut -f 1 /tmp/files.tsv | grep -qxF -- "$name"; then
		echo "place: $name removed"
		rm -f -- "$path"
	fi
done

release-tool verify --dir "$dst" >/dev/null || fail "the published version does not check"
echo "place: $version is published"
