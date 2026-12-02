package selector

import (
	"strings"
	"testing"

	"mdl/internal/core"
)

func testInfo() *core.MediaInfo {
	formats := []core.Format{
		{ID: "137", URL: "https://cdn.example/137", Protocol: core.ProtoHTTPS, Type: core.MediaVideoOnly, Ext: "mp4", VCodec: "avc1.640028", ACodec: "none", Width: 1920, Height: 1080, TBitrate: 4500},
		{ID: "22", URL: "https://cdn.example/22", Protocol: core.ProtoHTTPS, Type: core.MediaVideoOnly, Ext: "mp4", VCodec: "avc1.4d401f", ACodec: "none", Height: 720, TBitrate: 2500},
		{ID: "140", URL: "https://cdn.example/140", Protocol: core.ProtoHTTPS, Type: core.MediaAudioOnly, Ext: "m4a", VCodec: "none", ACodec: "mp4a.40.2", ABitrate: 128},
		{ID: "18", URL: "https://cdn.example/18", Protocol: core.ProtoHTTPS, Type: core.MediaVideoAudio, Ext: "mp4", VCodec: "avc1", ACodec: "mp4a", Height: 360, TBitrate: 800},
		{ID: "hls-720", URL: "https://cdn.example/master.m3u8", Protocol: core.ProtoHLS, Type: core.MediaVideoAudio, Ext: "mp4", VCodec: "avc1", ACodec: "mp4a", Height: 720, TBitrate: 2500},
	}
	return &core.MediaInfo{ID: "test", Title: "Test", Formats: formats}
}

func ids(selection Selection) string {
	groups := make([]string, 0, len(selection.Groups))
	for _, group := range selection.Groups {
		parts := make([]string, 0, len(group))
		for _, f := range group {
			parts = append(parts, f.ID)
		}
		groups = append(groups, strings.Join(parts, "+"))
	}
	return strings.Join(groups, ",")
}

func TestSelectExamples(t *testing.T) {
	t.Parallel()
	cases := []struct {
		expr, want string
	}{
		{"best", "hls-720"},
		{"b", "hls-720"},
		{"bv*+ba/b", "137+140"},
		{"bv[height<=720]+ba", "22+140"},
		{"ba", "140"},
		{"b[ext=mp4]/b", "hls-720"},
		{"137+140", "137+140"},
		{"bv[vcodec^=avc1]+ba[acodec^=mp4a]", "137+140"},
		{"bv*[filesize<500M]+ba", "137+140"},
		{"(bv+ba)/b,ba", "137+140,140"},
	}
	for _, tc := range cases {
		t.Run(tc.expr, func(t *testing.T) {
			t.Parallel()
			got, err := Select(testInfo(), tc.expr, "")
			if err != nil {
				t.Fatalf("Select(%q) = %v", tc.expr, err)
			}
			if ids(got) != tc.want {
				t.Fatalf("Select(%q) = %s, want %s", tc.expr, ids(got), tc.want)
			}
		})
	}
}

func TestSelectFallback(t *testing.T) {
	t.Parallel()
	info := testInfo()
	info.Formats = info.Formats[3:]
	got, err := Select(info, "bv*+ba/b", "")
	if err != nil || ids(got) != "hls-720" {
		t.Fatalf("fallback = %s, %v", ids(got), err)
	}
}

func TestSelectNoFormats(t *testing.T) {
	t.Parallel()
	_, err := Select(testInfo(), "bv[height<=100]+ba", "")
	if err == nil {
		t.Fatal("Select with impossible filter should fail")
	}
}

func TestSelectSortOverrides(t *testing.T) {
	t.Parallel()
	info := testInfo()
	got, err := Select(info, "bv", "res:720")
	if err != nil || ids(got) != "22" {
		t.Fatalf("Select with res cap = %s, %v", ids(got), err)
	}
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{"best", "bv*+ba/b", "(bv+ba)/b,ba", "bv[height<=720]+ba", "garbage["} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, expr string) {
		_, _ = Parse(expr)
	})
}
