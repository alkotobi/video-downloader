package extractors

import (
	"net/url"
	"testing"

	"mdl/internal/core"
)

func TestDirectMatch(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{
		"https://example.com/a.mp4", "https://example.com/a.M3U8?q=1", "https://example.com/a.mpd",
	} {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if !(&direct{}).Match(u) {
			t.Errorf("Match(%q) = false", raw)
		}
	}
	u, _ := url.Parse("https://example.com/page.html")
	if (&direct{}).Match(u) {
		t.Errorf("Match(%q) = true, want false", u)
	}
}

func TestDirectExtract(t *testing.T) {
	t.Parallel()
	e := &direct{}
	result, err := e.Extract(nil, "https://example.com/path/sample-video.mp4", nil)
	if err != nil {
		t.Fatalf("Extract = %v", err)
	}
	info := result.Single
	if err := info.Validate(); err != nil {
		t.Fatalf("Validate = %v", err)
	}
	if info.Title != "sample-video.mp4" || len(info.Formats) != 1 {
		t.Fatalf("info = %+v", info)
	}
	if info.Formats[0].Ext != "mp4" || info.Formats[0].Protocol != core.ProtoHTTPS {
		t.Fatalf("format = %+v", info.Formats[0])
	}
}
