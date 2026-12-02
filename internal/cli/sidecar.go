// Package cli: sidecar writing. This file writes metadata files (info.json,
// description, thumbnails, subtitles) next to a downloaded media file.
package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"mdl/internal/core"
	"mdl/internal/download"
	"mdl/internal/httpx"
)

// writeSidecars writes info-json, description, thumbnail, and subtitle files
// next to the media output file. Files that already exist are left untouched.
func writeSidecars(ctx context.Context, info *core.MediaInfo, o *core.Options, client *httpx.Client, mediaPath string) error {
	stem := strings.TrimSuffix(mediaPath, filepath.Ext(mediaPath))
	if o.WriteInfoJSON {
		if err := writeInfoJSON(info, stem+".info.json"); err != nil {
			return err
		}
	}
	if o.WriteDescription && info.Description != "" {
		if err := writeText(stem+".description", info.Description); err != nil {
			return err
		}
	}
	if o.WriteThumbnail && len(info.Thumbnails) > 0 {
		best := bestThumbnail(info.Thumbnails)
		p := stem + ".thumb.jpg"
		if err := downloadSidecar(ctx, best.URL, p, client); err != nil {
			return fmt.Errorf("download thumbnail: %w", err)
		}
	}
	if o.WriteSubs || o.WriteAutoSubs {
		if err := writeSubtitles(ctx, info, o, client, stem); err != nil {
			return err
		}
	}
	return nil
}

// writeInfoJSON writes MediaInfo as pretty JSON to path unless it exists.
func writeInfoJSON(info *core.MediaInfo, path string) error {
	if exists(path) {
		return nil
	}
	data, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return fmt.Errorf("encode info.json: %w", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write info.json: %w", err)
	}
	return nil
}

// writeText writes content to path unless it exists.
func writeText(path, content string) error {
	if exists(path) {
		return nil
	}
	if err := os.WriteFile(path, []byte(content+"\n"), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}
	return nil
}

// bestThumbnail returns the thumbnail with the largest area.
func bestThumbnail(thumbs []core.Thumbnail) core.Thumbnail {
	best := thumbs[0]
	maxArea := int64(best.Width) * int64(best.Height)
	for _, t := range thumbs[1:] {
		if int64(t.Width)*int64(t.Height) > maxArea {
			best = t
			maxArea = int64(best.Width) * int64(best.Height)
		}
	}
	return best
}

// writeSubtitles downloads matching subtitle tracks into a sidecar subdirectory.
func writeSubtitles(ctx context.Context, info *core.MediaInfo, o *core.Options, client *httpx.Client, stem string) error {
	dir := stem + ".subtitles"
	for lang, tracks := range info.Subtitles {
		if !matchLang(lang, o.SubLangs) {
			continue
		}
		for _, sub := range tracks {
			if sub.Auto && !o.WriteAutoSubs {
				continue
			}
			if !sub.Auto && !o.WriteSubs {
				continue
			}
			p := filepath.Join(dir, lang+"."+sub.Ext)
			if err := downloadSidecar(ctx, sub.URL, p, client); err != nil {
				return fmt.Errorf("download subtitle %s: %w", lang, err)
			}
		}
	}
	return nil
}

// downloadSidecar fetches a sidecar URL into dst via the HTTP downloader.
func downloadSidecar(ctx context.Context, rawURL, dst string, client *httpx.Client) error {
	if exists(dst) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", filepath.Dir(dst), err)
	}
	f := core.Format{ID: "sidecar", URL: rawURL, Protocol: core.ProtoHTTPS, Type: core.MediaImage}
	_, err := download.For(core.ProtoHTTPS, client).Download(ctx, &f, dst, download.NopSink{})
	return err
}

// matchLang reports whether lang is requested by the comma-separated want list.
// An empty or "all" want matches every language.
func matchLang(langs, want string) bool {
	if want == "" || want == "all" {
		return true
	}
	for _, l := range strings.Split(want, ",") {
		l = strings.TrimSpace(l)
		if l != "" && strings.HasPrefix(langs, l) {
			return true
		}
	}
	return false
}
