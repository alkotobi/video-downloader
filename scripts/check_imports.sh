#!/usr/bin/env bash
# Enforce the dependency direction table in AGENTS.md §4.1.
set -euo pipefail
fail=0
check() {
  local dir="$1" allowed="$2" f imp
  [ -d "$dir" ] || return 0
  while IFS= read -r f; do
    while IFS= read -r imp; do
      case "$imp" in
        mdl/internal/*)
          pkg=${imp#mdl/internal/}
          pkg=${pkg%%/*}
          case " $allowed " in
            *" $pkg "*) ;;
            *) echo "FAIL  $f imports internal/$pkg (allowed: $allowed)"; fail=1;;
          esac
          ;;
      esac
    done < <(grep -E '^\s*"mdl/internal/' "$f" 2>/dev/null | tr -d '"[:space:]' || true)
  done < <(find "$dir" -name '*.go' -type f)
}
check internal/core ""
check internal/httpx "core"
check internal/manifest "core"
check internal/extractor "core httpx jsrt"
check internal/extractors "core extractor httpx manifest"
check internal/selector "core"
check internal/template "core"
check internal/download "core httpx manifest"
check internal/mux "core"
check internal/archive ""
check internal/ui ""
check internal/config "core"
check internal/jsrt "core"
exit "$fail"
