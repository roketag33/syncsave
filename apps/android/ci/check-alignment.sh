#!/usr/bin/env bash
# Fails when a native library of an APK is not aligned on 16 KB, in the
# archive or in its ELF segments. Usage: check-alignment.sh <apk> <readelf>
# <zipalign> [<libraries expected, 2 by default>].
set -euo pipefail

apk="$1" readelf="$2" zipalign="$3" expected="${4:-2}"
"$zipalign" -c -P 16 -v 4 "$apk" | grep -E '\.so|Verification'
work="$(mktemp -d)"
unzip -q "$apk" 'lib/*' -d "$work"
count=0
while IFS= read -r so; do
  count=$((count + 1))
  while read -r align; do
    printf '%s: LOAD segment aligned on %s\n' "${so#"$work"/}" "$align"
    if (( align < 0x4000 )); then
      echo "::error::${so#"$work"/} is not aligned on 16 KB"
      exit 1
    fi
  done < <("$readelf" -lW "$so" | awk '$1 == "LOAD" { print $NF }')
done < <(find "$work" -name '*.so')
if (( count < expected )); then
  echo "::error::$count native libraries in $apk, at least $expected expected"
  exit 1
fi
