package yt

import (
	"testing"
)

func boolPtr(b bool) *bool { return &b }

func TestListArgs(t *testing.T) {
	got := listArgs("https://example.com/v/123")
	want := []string{"-J", "--flat-playlist", "--no-warnings", "https://example.com/v/123"}
	assertEqual(t, "listArgs", want, got)
}

func TestSearchArgs(t *testing.T) {
	cases := []struct {
		name  string
		query string
		n     int
		want  string
	}{
		{"default", "hats", 0, "ytsearch10:hats"},
		{"explicit", "cats", 25, "ytsearch25:cats"},
		{"min", "x", -5, "ytsearch10:x"},
		{"max", "x", 500, "ytsearch100:x"},
		{"trim", "  padded  ", 3, "ytsearch3:padded"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := searchArgs(tc.query, tc.n)
			if len(got) != 4 {
				t.Fatalf("searchArgs len = %d, want 4 (+ target)", len(got))
			}
			if got[len(got)-1] != tc.want {
				t.Fatalf("searchArgs target = %q, want %q", got[len(got)-1], tc.want)
			}
		})
	}
}

func TestDownloadArgs(t *testing.T) {
	cases := []struct {
		name     string
		req      DownloadRequest
		outDir   string
		tmpl     string
		mustHave []string
		mustNot  []string
	}{
		{
			name:     "single video",
			req:      DownloadRequest{URL: "https://x/1"},
			outDir:   "./dl",
			tmpl:     "%(title)s.%(ext)s",
			mustHave: []string{"--print", "after_move:YTGUI_DONE: %(filepath)s", "--", "https://x/1", "--no-overwrites", "./dl/%(title)s.%(ext)s"},
			mustNot:  []string{"--print-after-download", "--yes-playlist", "--no-playlist", "--format"},
		},
		{
			name:     "format and overwrite",
			req:      DownloadRequest{URL: "https://x/1", Format: "bestvideo+bestaudio/best", Overwrite: true},
			mustHave: []string{"--format", "bestvideo+bestaudio/best", "--overwrites"},
			mustNot:  []string{"--no-overwrites"},
		},
		{
			name:     "whole playlist",
			req:      DownloadRequest{URL: "https://x/pl", Playlist: boolPtr(true)},
			outDir:   "/a/b",
			tmpl:     "%(title)s",
			mustHave: []string{"--yes-playlist", "/a/b/%(title)s"},
			mustNot:  []string{"--no-playlist"},
		},
		{
			name:     "single item from link",
			req:      DownloadRequest{URL: "https://x/pl", Playlist: boolPtr(false)},
			mustHave: []string{"--no-playlist"},
			mustNot:  []string{"--yes-playlist"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := downloadArgs(tc.req, tc.outDir, tc.tmpl)
			for _, want := range tc.mustHave {
				if !contains(got, want) {
					t.Errorf("downloadArgs = %v, want to contain %q", got, want)
				}
			}
			for _, not := range tc.mustNot {
				if contains(got, not) {
					t.Errorf("downloadArgs = %v, want not to contain %q", got, not)
				}
			}
			assertURLLast(t, got, tc.req.URL)
		})
	}
}

// assertURLLast verifies the target URL is the last element and guarded by "--".
func assertURLLast(t *testing.T, args []string, url string) {
	t.Helper()
	if len(args) < 2 {
		t.Fatalf("downloadArgs = %v, too short", args)
	}
	if args[len(args)-1] != url {
		t.Errorf("downloadArgs last = %q, want %q", args[len(args)-1], url)
	}
	slash := len(args) - 2
	if slash < 0 || args[slash] != "--" {
		t.Errorf("downloadArgs[%d] = %q, want \"--\" before url", slash, args[slash])
	}
}

func TestSearchArgsGuard(t *testing.T) {
	// A query beginning with "-" must not be read as a flag by yt-dlp; the
	// search target is a single literal token, so this is inherently safe, but
	// we assert the constructed token rather than a bare flag.
	got := searchArgs("-o /pwned", 5)
	want := "ytsearch5:-o /pwned"
	if got[len(got)-1] != want {
		t.Fatalf("searchArgs guard = %q, want %q", got[len(got)-1], want)
	}
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func assertEqual(t *testing.T, name string, want, got []string) {
	t.Helper()
	if len(want) != len(got) {
		t.Fatalf("%s len = %d, want %d (%v)", name, len(got), len(want), got)
	}
	for i := range want {
		if want[i] != got[i] {
			t.Errorf("%s[%d] = %q, want %q", name, i, got[i], want[i])
		}
	}
}
