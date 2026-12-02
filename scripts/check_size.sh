#!/usr/bin/env bash
# Fail when a tracked file exceeds the line limit; warn above 800.
set -euo pipefail
HARD=1000
WARN=800
fail=0
if git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  files=$(git ls-files '*.go' '*.md' '*.sh' '*.toml' '*.yaml' '*.yml')
else
  files=$(find . -type f \( -name '*.go' -o -name '*.md' -o -name '*.sh' -o -name '*.toml' -o -name '*.yaml' -o -name '*.yml' \) -not -path './bin/*' -not -path './.git/*' | sed 's|^\./||')
fi
while IFS= read -r f; do
  [ -n "$f" ] || continue
  case "$f" in testdata/*|*go.sum|*_gen.go) continue;; esac
  [ -f "$f" ] || continue
  n=$(wc -l < "$f")
  if [ "$n" -gt "$HARD" ]; then
    echo "FAIL  $n  $f"
    fail=1
  elif [ "$n" -gt "$WARN" ]; then
    echo "WARN  $n  $f"
  fi
done <<< "$files"
exit "$fail"
