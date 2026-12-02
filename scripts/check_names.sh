#!/usr/bin/env bash
# Reject banned package names from AGENTS.md §4.5.
set -euo pipefail
fail=0
while IFS= read -r f; do
  for banned in util utils common helpers misc base shared; do
    if grep -Eq "^package ${banned}( |$)" "$f"; then
      echo "FAIL  $f uses banned package name '$banned'"
      fail=1
    fi
  done
done < <(find internal cmd -name '*.go' -type f 2>/dev/null)
exit "$fail"
