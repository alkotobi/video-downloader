package core_test

import (
	"testing"

	"mdl/internal/core"
)

func TestDefaultOptions(t *testing.T) {
	t.Parallel()
	o := core.DefaultOptions()
	if o.Format != "bv*+ba/b" {
		t.Errorf("Format = %q, want bv*+ba/b", o.Format)
	}
	if o.Output != "%(title)s [%(id)s].%(ext)s" {
		t.Errorf("Output = %q", o.Output)
	}
	if o.Retries != 10 || o.FragmentRetries != 5 {
		t.Errorf("Retries = %d, FragmentRetries = %d", o.Retries, o.FragmentRetries)
	}
	if o.ConcurrentFragments != 4 || o.ConcurrentChunks != 1 {
		t.Errorf("Concurrency defaults wrong: %d/%d", o.ConcurrentFragments, o.ConcurrentChunks)
	}
	if !o.NoOverwrites {
		t.Error("NoOverwrites should default to true")
	}
}
