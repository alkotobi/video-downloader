#!/usr/bin/env bash
# Scrub check: no credentials or signed URL parameters in fixtures or source.
set -euo pipefail
fail=0
pattern='(BEGIN (RSA |OPENSSH |EC )?PRIVATE KEY|Bearer [A-Za-z0-9._-]{20,}|AKIA[0-9A-Z]{16}|(secret|token|password|api_key)=[A-Za-z0-9]{24,})'
if grep -RIlE "$pattern" --include='*.html' --include='*.json' --include='*.txt' --include='*.go' testdata internal 2>/dev/null; then
  fail=1
fi
exit "$fail"
