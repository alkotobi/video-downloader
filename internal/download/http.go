package download

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"mdl/internal/core"
	"mdl/internal/httpx"
)

const copyBufferSize = 256 << 10

// HTTPConfig tunes the single-file downloader.
type HTTPConfig struct {
	NoContinue bool
	BufferSize int
	Now        func() time.Time
}

// HTTPDownloader downloads one URL with HEAD probing and .part resume support.
type HTTPDownloader struct {
	client *httpx.Client
	cfg    HTTPConfig
}

// NewHTTP returns a downloader using client and cfg.
func NewHTTP(client *httpx.Client, cfg HTTPConfig) *HTTPDownloader {
	if cfg.BufferSize <= 0 {
		cfg.BufferSize = copyBufferSize
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &HTTPDownloader{client: client, cfg: cfg}
}

// Download fetches f into dst, resuming a .part file when the server supports
// byte ranges. It returns the number of bytes written and never swallows errors.
func (d *HTTPDownloader) Download(ctx context.Context, f *core.Format, dst string, ev EventSink) (int64, error) {
	if ev == nil {
		ev = NopSink{}
	}
	if f == nil || f.URL == "" {
		return 0, fmt.Errorf("download: format has no URL")
	}
	total, ranges := d.probe(ctx, f)
	ev.Start(total, f.ID)
	part := dst + ".part"
	start, err := existingSize(part)
	if err != nil {
		ev.Finish(err)
		return 0, err
	}
	if d.cfg.NoContinue || !ranges || start == 0 || start >= total && total > 0 {
		start = 0
		if err := os.Remove(part); err != nil && !os.IsNotExist(err) {
			ev.Finish(err)
			return 0, err
		}
	}
	out, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		ev.Finish(err)
		return 0, fmt.Errorf("open %s: %w", part, err)
	}
	resp, err := d.open(ctx, f, start)
	if err != nil {
		out.Close()
		ev.Finish(err)
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK && start > 0 {
		if err := out.Truncate(0); err != nil {
			out.Close()
			ev.Finish(err)
			return 0, err
		}
		start = 0
	}
	buffer := make([]byte, d.cfg.BufferSize)
	written := start
	lastReport := d.cfg.Now()
	for {
		n, readErr := resp.Body.Read(buffer)
		if n > 0 {
			count, writeErr := out.Write(buffer[:n])
			written += int64(count)
			if writeErr != nil {
				out.Close()
				ev.Finish(writeErr)
				return written, fmt.Errorf("write %s: %w", part, writeErr)
			}
			now := d.cfg.Now()
			if now.Sub(lastReport) >= time.Second {
				ev.Progress(written, float64(written-start)/now.Sub(lastReport).Seconds(), 0)
				lastReport, start = now, written
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			out.Close()
			if total > 0 && written < total {
				readErr = fmt.Errorf("%w: got %d bytes, want %d: %v", core.ErrIncomplete, written, total, readErr)
			} else {
				readErr = fmt.Errorf("read %s: %w", httpx.Redact(f.URL), readErr)
			}
			ev.Finish(readErr)
			return written, readErr
		}
	}
	if err := out.Sync(); err != nil {
		out.Close()
		ev.Finish(err)
		return written, fmt.Errorf("sync %s: %w", part, err)
	}
	if err := out.Close(); err != nil {
		ev.Finish(err)
		return written, err
	}
	finalSize, err := fileSize(part)
	if err != nil {
		ev.Finish(err)
		return written, err
	}
	if total > 0 && finalSize != total {
		err = fmt.Errorf("%w: got %d bytes, want %d", core.ErrIncomplete, finalSize, total)
		ev.Finish(err)
		return finalSize, err
	}
	if err := os.Rename(part, dst); err != nil {
		ev.Finish(err)
		return finalSize, fmt.Errorf("rename %s to %s: %w", part, dst, err)
	}
	ev.Progress(finalSize, 0, 0)
	ev.Finish(nil)
	return finalSize, nil
}

func (d *HTTPDownloader) probe(ctx context.Context, f *core.Format) (int64, bool) {
	resp, err := d.client.Head(ctx, f.URL)
	if err != nil {
		return 0, false
	}
	defer resp.Body.Close()
	total := resp.ContentLength
	if total < 0 {
		total = 0
	}
	return total, strings.EqualFold(resp.Header.Get("Accept-Ranges"), "bytes")
}

func (d *HTTPDownloader) open(ctx context.Context, f *core.Format, start int64) (*http.Response, error) {
	if start == 0 {
		return d.client.Stream(ctx, f.URL, nil)
	}
	resp, err := d.client.Get(ctx, f.URL, httpx.WithHeader("Range", fmt.Sprintf("bytes=%d-", start)))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusPartialContent {
		resp.Body.Close()
		return d.client.Stream(ctx, f.URL, nil)
	}
	return resp, nil
}

func existingSize(path string) (int64, error) {
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

func fileSize(path string) (int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// For returns the downloader matching p with default worker settings.
func For(p core.Protocol, client *httpx.Client) Downloader {
	return ForWithWorkers(p, client, 0)
}

// ForWithWorkers returns the downloader matching p using workers for segments.
func ForWithWorkers(p core.Protocol, client *httpx.Client, workers int) Downloader {
	switch p {
	case core.ProtoHLS:
		return NewHLS(client, HLSConfig{Workers: workers})
	case core.ProtoDASH:
		return NewDASH(client, workers)
	default:
		return NewHTTP(client, HTTPConfig{})
	}
}
