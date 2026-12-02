// Package core error values: typed sentinels and the extractor error wrapper.
package core

import (
	"errors"
	"fmt"
)

// Sentinel errors used across packages and mapped to CLI exit codes (§21).
var (
	ErrUnsupportedURL = errors.New("unsupported URL")
	ErrNotFound       = errors.New("video not found or removed")
	ErrLoginRequired  = errors.New("login required")
	ErrGeoBlocked     = errors.New("content not available in your region")
	ErrDRM            = errors.New("content is DRM-protected; not supported")
	ErrRateLimited    = errors.New("rate limited by the site")
	ErrLive           = errors.New("live stream not supported without --live-from-start")
	ErrNoFormats      = errors.New("no format matches the selection")
	ErrIncomplete     = errors.New("download incomplete")
	ErrFFmpeg         = errors.New("ffmpeg error")
	ErrExtractor      = errors.New("extractor failed (site may have changed)")
	ErrInterrupted    = errors.New("interrupted")
)

// BatchError aggregates the per-item failures of a run that continued past
// them (--ignore-errors). Its exit code is the highest-severity item failure;
// callers detect it with errors.As.
type BatchError struct {
	Items []error
}

// Error reports the count of failed items.
func (e *BatchError) Error() string {
	return fmt.Sprintf("%d item(s) failed: %v", len(e.Items), e.Items)
}

// Unwrap exposes the item errors for errors.Is/errors.As traversal.
func (e *BatchError) Unwrap() []error { return e.Items }

// ExtractorError adds site context and an optional user-facing hint to an
// underlying error. Expected marks user/site conditions rather than bugs.
type ExtractorError struct {
	Extractor string
	URL       string
	Err       error
	Hint      string
	Expected  bool
}

// Error returns a stable, lowercase, single-line description.
func (e *ExtractorError) Error() string {
	if e == nil {
		return "<nil>"
	}
	msg := fmt.Sprintf("%s: %v", e.Extractor, e.Err)
	if e.URL != "" {
		msg += fmt.Sprintf(" (%s)", e.URL)
	}
	if e.Hint != "" {
		msg += ": " + e.Hint
	}
	return msg
}

// Unwrap lets callers use errors.Is with the sentinels above.
func (e *ExtractorError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// ExitCode maps an error to the CLI exit codes defined in MEDIA_DL_DESIGN.md §21.2.
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	if batchErr, ok := asBatch(err); ok {
		// A masked batch reports the highest-severity item; 3 if all are generic.
		severity := 3
		for _, item := range batchErr.Items {
			if c := ExitCode(item); c > severity {
				severity = c
			}
		}
		return severity
	}
	switch {
	case errors.Is(err, ErrUnsupportedURL):
		return 4
	case errors.Is(err, ErrLoginRequired):
		return 6
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrGeoBlocked), errors.Is(err, ErrDRM):
		return 7
	case errors.Is(err, ErrFFmpeg):
		return 8
	case errors.Is(err, ErrRateLimited), errors.Is(err, ErrIncomplete), errors.Is(err, ErrExtractor):
		return 1
	case errors.Is(err, ErrInterrupted):
		return 130
	default:
		return 1
	}
}

// asBatch reports whether err is or wraps a *BatchError.
func asBatch(err error) (*BatchError, bool) {
	var be *BatchError
	if errors.As(err, &be) {
		return be, true
	}
	return nil, false
}

// WrapExtractor returns err unchanged when it is nil, otherwise an
// ExtractorError that wraps err with the site name and URL attached.
func WrapExtractor(name, rawURL string, err error) error {
	if err == nil {
		return nil
	}
	var ee *ExtractorError
	if errors.As(err, &ee) {
		return err
	}
	return &ExtractorError{Extractor: name, URL: rawURL, Err: err}
}
