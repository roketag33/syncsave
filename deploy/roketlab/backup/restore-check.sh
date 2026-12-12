#!/bin/sh
# restore-check.sh DIR: the restoration exercise (AD-20, E02-REQ-60). DIR is
# a folder made by restore.sh (DIR/syncsave.dump and DIR/blobs/). The PG*
# variables of libpq (PGHOST, PGUSER, PGDATABASE, PGPASSWORD or
# PGPASSWORD_FILE) must point to an EMPTY database: the dump is restored
# into it, then every Version whose archive the Service keeps
# (blobs.location = 'service') must find its file
#   DIR/blobs/syncsave/<player>/v/<2 first hex>/<64 hex>.tar.zst
# It prints the number of Versions, of Heads and of missing archives, and
# exits 1, listing them, when one is missing.
set -eu

if [ "$#" -ne 1 ]; then
	echo "usage: restore-check.sh DIR" >&2
	exit 2
fi
dir="$1"
dump="$dir/syncsave.dump"
blobs="$dir/blobs"
if [ ! -f "$dump" ] || [ ! -d "$blobs" ]; then
	echo "$dir holds no syncsave.dump or no blobs folder (made by restore.sh?)" >&2
	exit 2
fi

if [ -n "${PGPASSWORD_FILE:-}" ]; then
	PGPASSWORD="$(cat "$PGPASSWORD_FILE")"
	export PGPASSWORD
fi

# The target database must be empty: never restore over live data.
tables="$(psql -X -At -v ON_ERROR_STOP=1 -c "SELECT count(*) FROM pg_tables WHERE schemaname = 'public'")"
if [ "$tables" != "0" ]; then
	echo "the database ${PGDATABASE:-} is not empty ($tables tables): use an empty one" >&2
	exit 2
fi

pg_restore --no-owner --no-privileges --exit-on-error --dbname="${PGDATABASE:?set PGDATABASE}" "$dump"

versions="$(psql -X -At -v ON_ERROR_STOP=1 -c "SELECT count(*) FROM versions")"
heads="$(psql -X -At -v ON_ERROR_STOP=1 -c "SELECT count(*) FROM saves WHERE head_version_id IS NOT NULL")"

list="$(mktemp)"
trap 'rm -f "$list"' EXIT
psql -X -At -F ' ' -v ON_ERROR_STOP=1 -c "
SELECT DISTINCT v.player_id::text, v.version_id
FROM versions v
JOIN blobs b ON b.player_id = v.player_id AND b.version_id = v.version_id
WHERE b.location = 'service'
ORDER BY 1, 2" >"$list"

archives=0
missing=0
while read -r player version; do
	[ -n "$player" ] || continue
	archives=$((archives + 1))
	digest="${version#sha256:}"
	prefix="${digest%"${digest#??}"}"
	file="$blobs/syncsave/$player/v/$prefix/$digest.tar.zst"
	if [ ! -f "$file" ]; then
		missing=$((missing + 1))
		echo "missing: syncsave/$player/v/$prefix/$digest.tar.zst"
	fi
done <"$list"

echo "versions: $versions"
echo "heads: $heads"
echo "service archives: $archives"
echo "missing archives: $missing"
if [ "$missing" -ne 0 ]; then
	exit 1
fi
