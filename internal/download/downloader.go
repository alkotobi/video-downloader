// Package download fetches media bytes from HTTP, HLS, and DASH sources.
package download

import (
	"context"
	"time"

	"mdl/internal/core"
)

// Downloader fetches one format into dst, a path without the .part suffix.
type Downloader interface {
	Download(ctx context.Context, f *core.Format, dst string, ev EventSink) (int64, error)
}

// EventSink receives progress updates from a download.
type EventSink interface {
	Start(total int64, label string)
	Progress(done int64, speedBps float64, eta time.Duration)
	Finish(err error)
}

// NopSink discards all download events.
type NopSink struct{}

// Start implements EventSink.
func (NopSink) Start(int64, string) {}

// Progress implements EventSink.
func (NopSink) Progress(int64, float64, time.Duration) {}

// Finish implements EventSink.
func (NopSink) Finish(error) {}
