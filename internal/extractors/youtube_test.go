// youtube_test.go verifies YouTube URL matching and extraction.
package extractors

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdl/internal/core"
	"mdl/internal/extractor"
	"mdl/internal/httpx"
	"mdl/internal/jsrt"
)

func TestYouTubeMatch(t *testing.T) {
	t.Parallel()
	cases := []struct {
		raw  string
		want bool
	}{
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ", true},
		{"https://youtube.com/watch?v=dQw4w9WgXcQ", true},
		{"https://m.youtube.com/watch?v=dQw4w9WgXcQ", true},
		{"https://youtu.be/dQw4w9WgXcQ", true},
		{"https://www.youtube.com/shorts/dQw4w9WgXcQ", true},
		{"https://www.youtube.com/live/dQw4w9WgXcQ", true},
		{"https://www.youtube.com/embed/dQw4w9WgXcQ", true},
		{"https://music.youtube.com/watch?v=dQw4w9WgXcQ", true},
		{"https://www.youtube.com/playlist?list=PL123", true},
		{"https://www.youtube.com/@handle", true},
		{"https://www.youtube.com/channel/UC123", true},
		{"https://example.com/watch?v=dQw4w9WgXcQ", false},
	}
	for _, tc := range cases {
		u, err := url.Parse(tc.raw)
		if err != nil {
			t.Fatalf("parse %s: %v", tc.raw, err)
		}
		if got := (&youtubeExtractor{}).Match(u); got != tc.want {
			t.Errorf("Match(%q)=%v want %v", tc.raw, got, tc.want)
		}
	}
}

func TestYouTubeExtractWatchPage(t *testing.T) {
	t.Parallel()
	fixture, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "youtube", "watch_page", "page.html"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client, err := httpx.New(httpx.Config{})
	if err != nil {
		t.Fatal(err)
	}
	deps := &extractor.Deps{HTTP: client, JS: jsrt.New()}
	raw := srv.URL + "/watch?v=dQw4w9WgXcQ"
	res, err := (&youtubeExtractor{}).Extract(context.Background(), raw, deps)
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	info := res.Single
	if info == nil || info.ID != "dQw4w9WgXcQ" || info.Title != "Test Video" {
		t.Fatalf("info=%+v", info)
	}
	if len(info.Formats) != 3 {
		t.Fatalf("formats=%d", len(info.Formats))
	}
	var hasVideo, hasAudio bool
	for _, f := range info.Formats {
		if f.HasVideo() {
			hasVideo = true
		}
		if f.HasAudio() && !f.HasVideo() {
			hasAudio = true
		}
		if f.URL == "" || strings.HasPrefix(f.URL, "cipher://") {
			t.Errorf("format %s unresolved url=%q", f.ID, f.URL)
		}
	}
	if !hasVideo || !hasAudio {
		t.Errorf("hasVideo=%v hasAudio=%v", hasVideo, hasAudio)
	}
	if err := info.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestYouTubePlaylistUnsupported(t *testing.T) {
	t.Parallel()
	client, err := httpx.New(httpx.Config{})
	if err != nil {
		t.Fatal(err)
	}
	deps := &extractor.Deps{HTTP: client}
	_, err = (&youtubeExtractor{}).Extract(context.Background(), "https://www.youtube.com/playlist?list=PL123", deps)
	if err == nil {
		t.Fatal("expected error")
	}
	if !isErrTarget(err, core.ErrUnsupportedURL) {
		t.Fatalf("err=%v want ErrUnsupportedURL", err)
	}
}

func TestYouTubeSignatureDecipher(t *testing.T) {
	t.Parallel()
	playerJS, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "youtube", "player_js", "base.js"))
	if err != nil {
		t.Fatal(err)
	}
	rt := jsrt.New()
	got, err := decipherSignature(rt, string(playerJS), "abcde")
	if err != nil {
		t.Fatalf("decipherSignature: %v", err)
	}
	// base.js does reverse + slice(1): "abcde" -> "edcba" -> "dcba"
	if got != "dcba" {
		t.Fatalf("got=%q want dcba", got)
	}
}

func isErrTarget(err, target error) bool {
	type unwrapper interface{ Unwrap() error }
	for e := err; e != nil; {
		if e == target {
			return true
		}
		u, ok := e.(unwrapper)
		if !ok {
			// also check wrapped slice? not needed
			break
		}
		e = u.Unwrap()
	}
	return false
}
