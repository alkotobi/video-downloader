package download

import (
	"context"
	"fmt"

	"mdl/internal/core"
	"mdl/internal/httpx"
	"mdl/internal/manifest/mpd"
)

// DASHDownloader resolves a DASH manifest before delegating to SegmentDownloader.
type DASHDownloader struct {
	client   *httpx.Client
	segments *SegmentDownloader
}

// NewDASH constructs a DASH downloader using client and workers.
func NewDASH(client *httpx.Client, workers int) *DASHDownloader {
	return &DASHDownloader{
		client:   client,
		segments: NewSegments(client, SegmentConfig{Workers: workers}),
	}
}

// Download resolves f's MPD if needed, then downloads its segments in order.
func (d *DASHDownloader) Download(ctx context.Context, f *core.Format, dst string, ev EventSink) (int64, error) {
	if f == nil {
		return 0, fmt.Errorf("download: nil DASH format")
	}
	resolved := *f
	if len(resolved.Segments) == 0 {
		body, err := d.client.GetString(ctx, resolved.URL)
		if err != nil {
			return 0, fmt.Errorf("fetch DASH manifest %s: %w", httpx.Redact(resolved.URL), err)
		}
		manifest, err := mpd.Parse([]byte(body), resolved.URL)
		if err != nil {
			return 0, fmt.Errorf("parse DASH manifest %s: %w", httpx.Redact(resolved.URL), err)
		}
		representation := findRepresentation(manifest, resolved.ID, resolved.Height)
		if representation == nil {
			return 0, fmt.Errorf("DASH manifest %s has no representation %q", httpx.Redact(resolved.URL), resolved.ID)
		}
		resolved.Segments = representation.Segments
	}
	if len(resolved.Segments) == 0 {
		return 0, fmt.Errorf("DASH representation %q has no segments", resolved.ID)
	}
	return d.segments.Download(ctx, &resolved, dst, ev)
}

func findRepresentation(manifest *mpd.MPD, id string, height int) *mpd.Representation {
	if len(manifest.Representations) == 0 {
		return nil
	}
	for i := range manifest.Representations {
		if id != "" && manifest.Representations[i].ID == id {
			return &manifest.Representations[i]
		}
	}
	for i := range manifest.Representations {
		if height > 0 && manifest.Representations[i].Height == height {
			return &manifest.Representations[i]
		}
	}
	return &manifest.Representations[0]
}

var _ Downloader = (*DASHDownloader)(nil)
