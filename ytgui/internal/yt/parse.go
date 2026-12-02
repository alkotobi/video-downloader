package yt

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// rawEntry captures the union of fields that matter for browsing and formats
// from yt-dlp's JSON shapes. Fields not present in a given record are zero.
type rawEntry struct {
	Type        string            `json:"_type"`
	Extractor   string            `json:"extractor_key"`
	Title       string            `json:"title"`
	ID          string            `json:"id"`
	URL         string            `json:"url"`
	WebpageURL  string            `json:"webpage_url"`
	OriginalURL string            `json:"original_url"`
	Duration    int               `json:"duration"`
	Channel     string            `json:"channel"`
	Uploader    string            `json:"uploader"`
	Description string            `json:"description"`
	Thumbnail   json.RawMessage   `json:"thumbnail"`
	Thumbnails  []thumbnailRaw    `json:"thumbnails"`
	Entries     []json.RawMessage `json:"entries"`
}

// thumbnailRaw is one entry in yt-dlp's thumbnails array. Search results use
// this shape instead of the single thumbnail string.
type thumbnailRaw struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// formatRaw captures one selectable format record.
type formatRaw struct {
	FormatID     string      `json:"format_id"`
	Extent       string      `json:"ext"`
	Height       int         `json:"height"`
	Width        int         `json:"width"`
	VCodec       string      `json:"vcodec"`
	ACodec       string      `json:"acodec"`
	Language     string      `json:"language"`
	VBR          json.Number `json:"vbr"`
	ABitrate     float64     `json:"abr"`
	FormatNote   string      `json:"format_note"`
	ManifestType string      `json:"manifest_type"`
	HasAudio     bool        `json:"has_audio"`
	HasVideo     bool        `json:"has_video"`
}

// parseBrowse decodes flat-playlist or single-item JSON into a Browse result.
func parseBrowse(raw []byte) (*Browse, error) {
	var root rawEntry
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf("yt: parse browse: %w", err)
	}

	if len(root.Entries) > 0 || root.Type == "playlist" {
		b := &Browse{IsPlaylist: true, Title: playlistTitle(root)}
		for _, e := range root.Entries {
			var entry rawEntry
			if err := json.Unmarshal(e, &entry); err != nil {
				continue // skip unpar.able nested entries
			}
			if entry.Type == "playlist" {
				continue // nested playlists are not downloadable items
			}
			b.Items = append(b.Items, entryToItem(entry))
		}
		return b, nil
	}

	item := entryToItem(root)
	if item.ID == "" && item.Title == "" {
		return nil, fmt.Errorf("yt: empty listing")
	}
	return &Browse{IsPlaylist: false, Title: item.Title, Items: []Item{item}}, nil
}

func playlistTitle(root rawEntry) string {
	if strings.TrimSpace(root.Title) != "" {
		return root.Title
	}
	return "playlist"
}

func entryToItem(e rawEntry) Item {
	it := Item{
		ID:          e.ID,
		Title:       e.Title,
		URL:         e.URL,
		Duration:    e.Duration,
		Channel:     e.Channel,
		Uploader:    e.Uploader,
		Description: e.Description,
	}
	if it.Channel == "" {
		it.Channel = e.Uploader
	}
	if it.Uploader == "" {
		it.Uploader = e.Channel
	}
	it.Thumbnail = extractThumbnail(e.Thumbnail)
	if it.Thumbnail == "" {
		it.Thumbnail = bestThumbnail(e.Thumbnails)
	}
	if !isWebURL(it.URL) {
		for _, candidate := range []string{e.WebpageURL, e.OriginalURL} {
			if isWebURL(candidate) {
				it.URL = candidate
				break
			}
		}
	}
	if !isWebURL(it.URL) && it.ID != "" {
		if strings.HasPrefix(e.Extractor, "Youtube") {
			it.URL = "https://www.youtube.com/watch?v=" + it.ID
		} else {
			it.URL = "yt-dlp://" + it.ID // non-network fallback for display only
		}
	}
	return it
}

// isWebURL reports whether s is an absolute http(s) URL. yt-dlp's flat
// playlist output sometimes puts a bare video id in "url".
func isWebURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// extractThumbnail reads a thumbnail that may be a string or an array of
// strings, returning the first non-empty value.
func extractThumbnail(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var arr []string
	if err := json.Unmarshal(raw, &arr); err == nil {
		for _, t := range arr {
			if strings.TrimSpace(t) != "" {
				return t
			}
		}
	}
	return ""
}

// bestThumbnail returns the largest URL from yt-dlp's thumbnails array.
func bestThumbnail(ts []thumbnailRaw) string {
	best := ""
	bestArea := -1
	for _, t := range ts {
		u := strings.TrimSpace(t.URL)
		if u == "" {
			continue
		}
		area := t.Width * t.Height
		if area > bestArea {
			best = u
			bestArea = area
		}
	}
	return best
}

// parseFormats decodes the `--format json` output and returns the selectable
// formats sorted by descending resolution.
func parseFormats(raw []byte) ([]Format, error) {
	var doc struct {
		Formats []formatRaw `json:"formats"`
		Title   string      `json:"title"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("yt: parse formats: %w", err)
	}
	out := make([]Format, 0, len(doc.Formats))
	for _, f := range doc.Formats {
		if f.FormatID == "" {
			continue
		}
		out = append(out, Format{
			ID:       f.FormatID,
			Ext:      f.Extent,
			Height:   f.Height,
			Width:    f.Width,
			HasVideo: f.HasVideo || f.VCodec != "none",
			HasAudio: f.HasAudio || f.ACodec != "none",
			Language: f.Language,
			VBR:      f.VBR.String(),
			Note:     f.FormatNote,
			Manifest: f.ManifestType,
			VCodec:   f.VCodec,
			ABitrate: f.ABitrate,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Height != out[j].Height {
			return out[i].Height > out[j].Height
		}
		if out[i].HasVideo != out[j].HasVideo {
			return out[i].HasVideo
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}
