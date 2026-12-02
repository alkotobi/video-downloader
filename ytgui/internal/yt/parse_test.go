package yt

import "testing"

func TestParseBrowseSingle(t *testing.T) {
	raw := []byte(`{"id":"abc","title":"Hello","url":"https://x/v/abc",
		"duration":123,"channel":"ChanA","uploader":"ChanA","thumbnail":"https://i/v.jpg"}`)
	b, err := parseBrowse(raw)
	if err != nil {
		t.Fatalf("parseBrowse: %v", err)
	}
	if b.IsPlaylist {
		t.Error("expected a single item, got a playlist")
	}
	if len(b.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(b.Items))
	}
	it := b.Items[0]
	if it.ID != "abc" || it.Title != "Hello" || it.Duration != 123 {
		t.Errorf("item = %+v", it)
	}
	if it.Thumbnail != "https://i/v.jpg" {
		t.Errorf("thumbnail = %q", it.Thumbnail)
	}
	if it.Channel != "ChanA" {
		t.Errorf("channel = %q, want ChanA", it.Channel)
	}
}

func TestParseBrowsePlaylist(t *testing.T) {
	raw := []byte(`{"_type":"playlist","title":"My List","entries":[
		{"id":"1","title":"One","url":"https://x/1","duration":10,"channel":"C"},
		{"id":"2","title":"Two","url":"https://x/2","duration":20,"channel":"C"}
	]}`)
	b, err := parseBrowse(raw)
	if err != nil {
		t.Fatalf("parseBrowse: %v", err)
	}
	if !b.IsPlaylist {
		t.Error("expected a playlist")
	}
	if b.Title != "My List" {
		t.Errorf("title = %q, want My List", b.Title)
	}
	if len(b.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(b.Items))
	}
	if b.Items[0].ID != "1" || b.Items[1].ID != "2" {
		t.Errorf("item ids = %q,%q, want 1,2", b.Items[0].ID, b.Items[1].ID)
	}
}

func TestParseBrowseThumbnailArray(t *testing.T) {
	// yt-dlp emits the thumbnail as either a string or an array; the array
	// case skips empty entries and returns the first non-empty value.
	raw := []byte(`{"id":"a","title":"T","thumbnail":["", "https://i/real.jpg"]}`)
	b, err := parseBrowse(raw)
	if err != nil {
		t.Fatalf("parseBrowse: %v", err)
	}
	if got := b.Items[0].Thumbnail; got != "https://i/real.jpg" {
		t.Errorf("thumbnail = %q, want https://i/real.jpg", got)
	}
	rawString := []byte(`{"id":"a","title":"T","thumbnail":"https://i/single.jpg"}`)
	b2, err := parseBrowse(rawString)
	if err != nil {
		t.Fatalf("parseBrowse single: %v", err)
	}
	if got := b2.Items[0].Thumbnail; got != "https://i/single.jpg" {
		t.Errorf("thumbnail = %q, want https://i/single.jpg", got)
	}
}

func TestParseBrowseThumbnailsArray(t *testing.T) {
	// yt-dlp search results expose thumbnails as objects; prefer the largest.
	raw := []byte(`{"id":"a","title":"T","thumbnails":[
		{"url":"https://i/small.jpg","width":120,"height":90},
		{"url":"https://i/large.jpg","width":480,"height":360}]}`)
	b, err := parseBrowse(raw)
	if err != nil {
		t.Fatalf("parseBrowse: %v", err)
	}
	if got := b.Items[0].Thumbnail; got != "https://i/large.jpg" {
		t.Errorf("thumbnail = %q, want https://i/large.jpg", got)
	}
}

func TestParseBrowsePrefersWebpageURL(t *testing.T) {
	// Flat-playlist output has url=null but a real webpage_url; downloads must
	// target the webpage URL, not a synthetic yt-dlp:// id.
	raw := []byte(`{"_type":"video","id":"m4YkowlqGwI","title":"T",
		"extractor_key":"Youtube",
		"webpage_url":"https://www.youtube.com/watch?v=m4YkowlqGwI"}`)
	b, err := parseBrowse(raw)
	if err != nil {
		t.Fatalf("parseBrowse: %v", err)
	}
	if got := b.Items[0].URL; got != "https://www.youtube.com/watch?v=m4YkowlqGwI" {
		t.Errorf("url = %q, want webpage_url", got)
	}
}

func TestParseBrowseYouTubeIDFallback(t *testing.T) {
	raw := []byte(`{"id":"abc123","title":"T","extractor_key":"Youtube"}`)
	b, err := parseBrowse(raw)
	if err != nil {
		t.Fatalf("parseBrowse: %v", err)
	}
	if got := b.Items[0].URL; got != "https://www.youtube.com/watch?v=abc123" {
		t.Errorf("url = %q, want youtube watch url", got)
	}
}

func TestParseBrowseSubtitlesObject(t *testing.T) {
	// yt-dlp's "subtitles" is a map of language -> tracks, not a string.
	// Decoding it into a string aborted the whole listing.
	raw := []byte(`{"id":"x","title":"T","url":"https://x/v",
		"subtitles":{"en":[{"ext":"vtt","url":"https://x/en.vtt"}]}}`)
	b, err := parseBrowse(raw)
	if err != nil {
		t.Fatalf("parseBrowse: %v", err)
	}
	if len(b.Items) != 1 || b.Items[0].ID != "x" {
		t.Errorf("items = %+v, want one item x", b.Items)
	}
}

func TestParseBrowseSkipsNestedPlaylist(t *testing.T) {
	raw := []byte(`{"_type":"playlist","title":"L","entries":[
		{"_type":"playlist","title":"Nested"},
		{"id":"v","title":"V","url":"https://x/v"}
	]}`)
	b, err := parseBrowse(raw)
	if err != nil {
		t.Fatalf("parseBrowse: %v", err)
	}
	if len(b.Items) != 1 {
		t.Fatalf("items = %d, want 1 (nested playlist skipped)", len(b.Items))
	}
	if b.Items[0].ID != "v" {
		t.Errorf("item id = %q, want v", b.Items[0].ID)
	}
}

func TestParseFormats(t *testing.T) {
	raw := []byte(`{"title":"x","formats":[
		{"format_id":"18","ext":"mp4","height":360,"width":640,"acodec":"aac","vcodec":"avc","format_note":"360p","vbr":128.5},
		{"format_id":"137","ext":"mp4","height":1080,"width":1920,"acodec":"none","vcodec":"avc","vbr":null}
	]}`)
	f, err := parseFormats(raw)
	if err != nil {
		t.Fatalf("parseFormats: %v", err)
	}
	if len(f) != 2 {
		t.Fatalf("formats = %d, want 2", len(f))
	}
	// Highest resolution sorts first.
	if f[0].ID != "137" || f[0].Height != 1080 {
		t.Errorf("top format = %+v, want 137/1080p", f[0])
	}
	if f[0].HasAudio {
		t.Error("1080p video-only should not have audio")
	}
	if !f[1].HasAudio {
		t.Error("18 should have audio (acodec aac)")
	}
	if f[1].VBR != "128.5" {
		t.Errorf("vbr = %q, want 128.5 (numeric yt-dlp field)", f[1].VBR)
	}
	if f[0].VBR != "" {
		t.Errorf("vbr = %q, want empty for null", f[0].VBR)
	}
}

func TestParseBrowseUnparseable(t *testing.T) {
	if _, err := parseBrowse([]byte("not json")); err == nil {
		t.Error("expected error for non-JSON input")
	}
}
