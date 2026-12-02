package yt

import "testing"

func TestThumbnailForURL(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"watch", "https://www.youtube.com/watch?v=LPZh9BOjkQs", "https://i.ytimg.com/vi/LPZh9BOjkQs/hqdefault.jpg"},
		{"short link", "https://youtu.be/LPZh9BOjkQs?t=3", "https://i.ytimg.com/vi/LPZh9BOjkQs/hqdefault.jpg"},
		{"shorts", "https://youtube.com/shorts/LPZh9BOjkQs", "https://i.ytimg.com/vi/LPZh9BOjkQs/hqdefault.jpg"},
		{"embed", "https://www.youtube-nocookie.com/embed/LPZh9BOjkQs", "https://i.ytimg.com/vi/LPZh9BOjkQs/hqdefault.jpg"},
		{"live", "https://m.youtube.com/live/LPZh9BOjkQs", "https://i.ytimg.com/vi/LPZh9BOjkQs/hqdefault.jpg"},
		{"playlist", "https://www.youtube.com/playlist?list=PL123", ""},
		{"bad id", "https://youtu.be/short", ""},
		{"other site", "https://vimeo.com/123", ""},
		{"malformed", "://", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ThumbnailForURL(tc.in); got != tc.want {
				t.Fatalf("ThumbnailForURL(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
