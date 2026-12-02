package yt

import (
	"net/url"
	"strings"
)

// ThumbnailForURL derives a stable thumbnail URL for a YouTube video URL when
// older history rows were saved before thumbnails were persisted. It returns ""
// for non-YouTube or non-video URLs and performs no I/O.
func ThumbnailForURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	var id string
	switch host {
	case "youtu.be":
		id = strings.Trim(u.Path, "/")
	case "youtube.com", "m.youtube.com", "music.youtube.com", "youtube-nocookie.com":
		path := strings.Trim(u.Path, "/")
		switch {
		case path == "watch":
			id = u.Query().Get("v")
		case strings.HasPrefix(path, "shorts/"):
			id = strings.TrimPrefix(path, "shorts/")
		case strings.HasPrefix(path, "embed/"):
			id = strings.TrimPrefix(path, "embed/")
		case strings.HasPrefix(path, "live/"):
			id = strings.TrimPrefix(path, "live/")
		}
	}
	return youtubeThumbnail(id)
}

// youtubeThumbnail validates an 11-character YouTube video id and returns the
// always-available hqdefault image URL.
func youtubeThumbnail(id string) string {
	if len(id) != 11 {
		return ""
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') &&
			!(r >= '0' && r <= '9') && r != '_' && r != '-' {
			return ""
		}
	}
	return "https://i.ytimg.com/vi/" + id + "/hqdefault.jpg"
}
