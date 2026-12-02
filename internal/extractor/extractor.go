// Package extractor defines the site extractor contract and registry.
package extractor

import (
	"context"
	"log/slog"
	"net/url"

	"mdl/internal/core"
	"mdl/internal/httpx"
	"mdl/internal/jsrt"
)

// Extractor handles one website. Implementations must not perform I/O in Match.
type Extractor interface {
	Name() string
	Match(u *url.URL) bool
	Extract(ctx context.Context, rawURL string, deps *Deps) (*core.Result, error)
}

// Deps is the injected dependency set for one extraction.
type Deps struct {
	HTTP    *httpx.Client
	Options *core.Options
	Log     *slog.Logger
	JS      *jsrt.Runtime
}

// Suspender is implemented by extractors that can score fuzzy URL matches.
type Suspender interface {
	Suspect(u *url.URL) int
}

// LoginRequired is implemented by extractors that know they need credentials.
type LoginRequired interface {
	NeedsLogin() bool
}

// Describer supplies a one-line description for `mdl extractors`.
type Describer interface {
	Describe() string
}
