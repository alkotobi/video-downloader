#!/usr/bin/env bash
# Enforce coverage floors from AGENTS.md §12.5 on packages that exist.
set -uo pipefail
floors='core:70 download:80 httpx:80 manifest/m3u8:80 manifest/mpd:80 selector:80 template:80 archive:80'
out=$(mktemp)
go test -cover ./... > "$out" 2>&1 || { cat "$out"; rm -f "$out"; exit 1; }
fail=0
for spec in $floors; do
  pkg=${spec%%:*}
  floor=${spec##*:}
  line=$(grep "mdl/internal/$pkg" "$out" | grep 'coverage:' | head -1 || true)
  [ -n "$line" ] || continue
  pct=$(echo "$line" | sed -n 's/.*coverage: \([0-9.]*\)%.*/\1/p')
  awk -v p="$pct" -v f="$floor" -v pkg="$pkg" 'BEGIN { if (p+0 < f+0) { print "FAIL  " pkg " coverage " p "% < " f "%"; exit 1 } }' || fail=1
done
rm -f "$out"
exit "$fail"
