package core_test

import (
	"errors"
	"testing"

	"mdl/internal/core"
)

func TestExtractorErrorWrapsSentinel(t *testing.T) {
	t.Parallel()
	err := &core.ExtractorError{Extractor: "site", URL: "https://site.example/v/1", Err: core.ErrLoginRequired, Hint: "use --cookies"}
	if !errors.Is(err, core.ErrLoginRequired) {
		t.Fatalf("errors.Is(%v, ErrLoginRequired) = false, want true", err)
	}
	if got := err.Error(); got == "" {
		t.Fatal("Error() is empty")
	}
}

func TestExtractorErrorExpectedFlag(t *testing.T) {
	t.Parallel()
	err := &core.ExtractorError{Err: core.ErrNotFound, Expected: true}
	if !err.Expected {
		t.Fatal("Expected flag lost")
	}
	if errors.Is(err, core.ErrDRM) {
		t.Fatal("errors.Is matched unrelated sentinel")
	}
}

func TestBatchErrorExitCode(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		err  error
		want int
	}{{
		name: "all generic defaults to 3",
		err:  &core.BatchError{Items: []error{errors.New("boom")}},
		want: 3,
	}, {
		name: "highest severity wins",
		err:  &core.BatchError{Items: []error{errors.New("boom"), core.ErrFFmpeg}},
		want: 8,
	}, {
		name: "interrupted item reported",
		err:  &core.BatchError{Items: []error{core.ErrInterrupted}},
		want: 130,
	}}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := core.ExitCode(tc.err); got != tc.want {
				t.Fatalf("ExitCode(%v) = %d, want %d", tc.err, got, tc.want)
			}
		})
	}
}

func TestSentinelsAreDistinct(t *testing.T) {
	t.Parallel()
	sentinels := []error{
		core.ErrUnsupportedURL, core.ErrNotFound, core.ErrLoginRequired, core.ErrGeoBlocked,
		core.ErrDRM, core.ErrRateLimited, core.ErrLive, core.ErrNoFormats, core.ErrIncomplete,
		core.ErrFFmpeg, core.ErrExtractor, core.ErrInterrupted,
	}
	seen := make(map[error]bool)
	for _, sentinel := range sentinels {
		if sentinel == nil || seen[sentinel] {
			t.Fatalf("nil or duplicate sentinel: %v", sentinel)
		}
		seen[sentinel] = true
	}
}
