// Package extractors contains one self-registering extractor per website.
// This file implements direct media links (plain files and manifests).
package extractors

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net/url"
	"path"
	"strings"

	"mdl/internal/core"
	"mdl/internal/extractor"
)

var directExtensions = map[string]bool{
	".mp4": true, ".webm": true, ".mkv": true, ".mov": true, ".mp3": true,
	".m4a": true, ".ogg": true, ".wav": true, ".flac": true, ".m3u8": true, ".mpd": true,
}

type direct struct{}

func init() { extractor.Register(&direct{}) }

// Name returns the registry key for direct links.
func (*direct) Name() string { return "direct" }

// Match reports whether u points at a supported media file or manifest.
func (*direct) Match(u *url.URL) bool {
	if u == nil || u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	return directExtensions[strings.ToLower(path.Ext(u.Path))]
}

// Extract builds a single-format MediaInfo from a direct media URL.
func (*direct) Extract(ctx context.Context, rawURL string, deps *extractor.Deps) (*core.Result, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, &core.ExtractorError{Extractor: "direct", URL: rawURL, Err: core.ErrUnsupportedURL}
	}
	_ = ctx
	_ = deps
	ext := strings.TrimPrefix(strings.ToLower(path.Ext(u.Path)), ".")
	if ext == "" {
		ext = "mp4"
	}
	sum := sha1.Sum([]byte(rawURL))
	info := &core.MediaInfo{
		ID:         hex.EncodeToString(sum[:])[:12],
		Extractor:  "direct",
		WebpageURL: rawURL,
		Title:      path.Base(u.Path),
		Formats: []core.Format{{
			ID:       "direct",
			URL:      rawURL,
			Protocol: protocolForExt(ext),
			Type:     core.MediaVideoAudio,
			Ext:      ext,
		}},
	}
	if err := info.Validate(); err != nil {
		return nil, &core.ExtractorError{Extractor: "direct", URL: rawURL, Err: fmt.Errorf("validate: %w", err)}
	}
	return &core.Result{Single: info}, nil
}

func protocolForExt(ext string) core.Protocol {
	switch ext {
	case "m3u8":
		return core.ProtoHLS
	case "mpd":
		return core.ProtoDASH
	default:
		return core.ProtoHTTPS
	}
}
