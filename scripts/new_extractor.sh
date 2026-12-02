#!/usr/bin/env bash
# Scaffold a new site extractor and its test/fixture folder.
set -euo pipefail
name=${1:-}
if [ -z "$name" ] || ! [[ "$name" =~ ^[a-z][a-z0-9_]*$ ]]; then
  echo "usage: new_extractor.sh NAME  (lowercase letters, digits, underscore)" >&2
  exit 2
fi
file="internal/extractors/${name}.go"
test="internal/extractors/${name}_test.go"
[ -e "$file" ] && { echo "$file already exists" >&2; exit 1; }
mkdir -p "testdata/fixtures/$name"
cat > "$file" <<EOF
// Package extractors contains one self-registering extractor per website.
// This file implements the $name site; it performs no work outside Extract.
package extractors

import (
	"context"
	"net/url"
	"regexp"

	"mdl/internal/core"
	"mdl/internal/extractor"
)

var ${name}Re = regexp.MustCompile(\`^https?://(?:www\.)?${name}\.example/watch/(?P<id>[A-Za-z0-9_-]+)\`)

type ${name} struct{}

func init() { extractor.Register(&${name}{}) }

// Name returns the unique lowercase registry key for this site.
func (*${name}) Name() string { return "$name" }

// Match reports whether u is a supported URL for this site; it performs no I/O.
func (*${name}) Match(u *url.URL) bool { return ${name}Re.MatchString(u.String()) }

// Extract fetches rawURL and returns the media it describes.
// It returns a wrapped core.ErrExtractor when the page cannot be parsed.
func (*${name}) Extract(ctx context.Context, rawURL string, deps *extractor.Deps) (*core.Result, error) {
	m := ${name}Re.FindStringSubmatch(rawURL)
	if m == nil {
		return nil, &core.ExtractorError{Extractor: "$name", URL: rawURL, Err: core.ErrUnsupportedURL}
	}
	id := m[${name}Re.SubexpIndex("id")]
	_ = ctx
	_ = deps
	return nil, &core.ExtractorError{Extractor: "$name", URL: rawURL, Err: core.ErrExtractor, Hint: "implement Extract for $name"}
}
EOF
cat > "$test" <<EOF
package extractors

import (
	"net/url"
	"testing"
)

func Test${name}Match(t *testing.T) {
	u, err := url.Parse("https://${name}.example/watch/abc123")
	if err != nil {
		t.Fatal(err)
	}
	if !(&${name}{}).Match(u) {
		t.Fatalf("Match(%q) = false, want true", u)
	}
}
EOF
echo "created $file and $test"
