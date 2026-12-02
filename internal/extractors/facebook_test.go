// facebook_test.go verifies Facebook URL matching and extraction strategies.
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
)

func TestFacebookMatch(t *testing.T) {
	t.Parallel()
	cases := []struct {
		raw  string
		want bool
	}{
		{"https://www.facebook.com/watch/?v=1234567890", true},
		{"https://facebook.com/watch/?v=1234567890", true},
		{"https://m.facebook.com/watch/?v=1234567890", true},
		{"https://www.facebook.com/somepage/videos/1234567890", true},
		{"https://www.facebook.com/reel/1234567890", true},
		{"https://www.facebook.com/story.php?story_fbid=1234567890&id=1", true},
		{"https://www.facebook.com/share/v/AbCdEf123/", true},
		{"https://fb.watch/AbCdEf123/", true},
		{"https://example.com/watch/?v=1234567890", false},
		{"https://www.facebook.com/profile.php?id=1", false},
	}
	for _, tc := range cases {
		u, err := url.Parse(tc.raw)
		if err != nil {
			t.Fatalf("parse %s: %v", tc.raw, err)
		}
		got := (&facebookExtractor{}).Match(u)
		if got != tc.want {
			t.Errorf("Match(%q)=%v, want %v", tc.raw, got, tc.want)
		}
	}
}

func TestFacebookExtractPublicVideo(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "facebook", "public_video", "page.html"))
		if err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write(b)
	}))
	defer srv.Close()

	client, err := httpx.New(httpx.Config{})
	if err != nil {
		t.Fatal(err)
	}
	deps := &extractor.Deps{HTTP: client}
	// Use a URL whose ID is parseable and that routes to our test server by overriding host is hard;
	// instead pass a facebook-shaped URL but serve via a custom transport? Simpler: test through fetch by
	// using a URL the extractor will resolve directly (no fb.watch) and patch via a redirect server.
	// We'll construct a server that serves the fixture at /watch/?v=1234567890 and pass that URL but
	// the extractor checks host match in Match only; Extract takes rawURL and fetches it.
	// So use a facebook.com URL won't hit our server. We need to pass our server URL - but Match won't match.
	// Extract doesn't call Match; we can call Extract directly with deps pointing to our server.
	// The extractor fetches rawURL as-is. So give it srv.URL + "/watch/?v=1234567890".
	raw := srv.URL + "/watch/?v=1234567890"
	// But resolveURL will not redirect (not fb.watch/share). fetchPage will GET rawURL - fine.
	// extractFacebookID will find 1234567890 from URL.
	res, err := (&facebookExtractor{}).Extract(context.Background(), raw, deps)
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if res == nil || res.Single == nil {
		t.Fatal("expected single result")
	}
	info := res.Single
	if info.ID != "1234567890" {
		t.Errorf("ID=%q", info.ID)
	}
	if info.Title == "" {
		t.Error("empty title")
	}
	if len(info.Formats) == 0 {
		t.Fatal("no formats")
	}
	var hasHD, hasSD bool
	for _, f := range info.Formats {
		if f.ID == "hd" {
			hasHD = true
			if !strings.Contains(f.URL, "hd.mp4") {
				t.Errorf("hd url=%q", f.URL)
			}
		}
		if f.ID == "sd" {
			hasSD = true
		}
		if f.Headers["Referer"] == "" || f.Headers["User-Agent"] == "" {
			t.Errorf("format %s missing headers", f.ID)
		}
	}
	if !hasHD || !hasSD {
		t.Errorf("hasHD=%v hasSD=%v formats=%+v", hasHD, hasSD, info.Formats)
	}
}

func TestFacebookLoginWall(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "facebook", "login_wall", "page.html"))
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(b)
	}))
	defer srv.Close()

	client, err := httpx.New(httpx.Config{})
	if err != nil {
		t.Fatal(err)
	}
	deps := &extractor.Deps{HTTP: client}
	_, err = (&facebookExtractor{}).Extract(context.Background(), srv.URL+"/watch/?v=9999999999", deps)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "login required") && !isErr(err, core.ErrLoginRequired) {
		t.Fatalf("err=%v, want ErrLoginRequired", err)
	}
}

func isErr(err, target error) bool {
	if err == nil {
		return false
	}
	// errors.Is through wrapping
	type unwrapper interface{ Unwrap() error }
	for e := err; e != nil; {
		if e == target {
			return true
		}
		u, ok := e.(unwrapper)
		if !ok {
			break
		}
		e = u.Unwrap()
	}
	return false
}
