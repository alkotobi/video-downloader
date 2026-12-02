package download

import (
	"context"
	"fmt"

	"mdl/internal/core"
	"mdl/internal/httpx"
	"mdl/internal/manifest/m3u8"
)

// HLSConfig tunes HLS playlist resolution and segment fetching.
type HLSConfig struct {
	Workers int
}

// HLSDownloader resolves an HLS playlist before delegating to SegmentDownloader.
type HLSDownloader struct {
	client   *httpx.Client
	segments *SegmentDownloader
}

// NewHLS constructs an HLS downloader using client and cfg.
func NewHLS(client *httpx.Client, cfg HLSConfig) *HLSDownloader {
	return &HLSDownloader{
		client:   client,
		segments: NewSegments(client, SegmentConfig{Workers: cfg.Workers}),
	}
}

// Download resolves f's playlist if needed, then downloads its segments in order.
func (d *HLSDownloader) Download(ctx context.Context, f *core.Format, dst string, ev EventSink) (int64, error) {
	if f == nil {
		return 0, fmt.Errorf("download: nil HLS format")
	}
	resolved := *f
	for attempt := 0; len(resolved.Segments) == 0 && attempt < 2; attempt++ {
		body, err := d.client.GetString(ctx, resolved.URL)
		if err != nil {
			return 0, fmt.Errorf("fetch HLS playlist %s: %w", httpx.Redact(resolved.URL), err)
		}
		playlist, err := m3u8.Parse([]byte(body), resolved.URL)
		if err != nil {
			return 0, fmt.Errorf("parse HLS playlist %s: %w", httpx.Redact(resolved.URL), err)
		}
		if len(playlist.Variants) > 0 {
			resolved.URL = selectVariant(playlist.Variants, resolved.Height)
			continue
		}
		resolved.Segments = playlist.Segments
		if playlist.Encryption != nil {
			resolved.Encryption = playlist.Encryption
		}
	}
	if len(resolved.Segments) == 0 {
		return 0, fmt.Errorf("HLS playlist %s has no segments", httpx.Redact(resolved.URL))
	}
	return d.segments.Download(ctx, &resolved, dst, ev)
}

func selectVariant(variants []m3u8.Variant, height int) string {
	best := &variants[0]
	for i := range variants {
		variant := &variants[i]
		if height > 0 && variant.Height == height {
			return variant.URI
		}
		if variant.Bandwidth > best.Bandwidth || variant.AverageBandwidth > best.AverageBandwidth {
			best = variant
		}
	}
	return best.URI
}

var _ Downloader = (*HLSDownloader)(nil)
