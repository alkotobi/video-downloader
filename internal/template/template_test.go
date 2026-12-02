package template

import (
	"strings"
	"testing"
)

func TestRender(t *testing.T) {
	t.Parallel()
	fields := map[string]any{
		"title":       "My Video",
		"id":          "abc123",
		"ext":         "mp4",
		"height":      720,
		"upload_date": "20240102",
	}
	cases := []struct {
		name, tmpl, want string
	}{
		{"basic", "%(title)s [%(id)s].%(ext)s", "My Video [abc123].mp4"},
		{"literal percent", "100%% %(title)s", "100% My Video"},
		{"zero padded number", "%(height)05d", "00720"},
		{"truncated string", "%(title).3s", "My "},
		{"default for missing", "%(missing|unknown)s", "unknown"},
		{"date reformat", "%(upload_date>%Y-%m-%d)s", "2024-01-02"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := Render(tc.tmpl, fields)
			if err != nil {
				t.Fatalf("Render(%q) = %v", tc.tmpl, err)
			}
			if got != tc.want {
				t.Fatalf("Render(%q) = %q, want %q", tc.tmpl, got, tc.want)
			}
		})
	}
}

func TestRenderUnknownField(t *testing.T) {
	t.Parallel()
	if _, err := Render("%(nope)s", nil); err == nil {
		t.Fatal("Render with unknown field should fail")
	}
}

func TestSanitizeFilename(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, in, want string
		opts           SanitizeOptions
	}{
		{"windows invalid", `a<b:c>d"e/f\g|h?i*j`, "a_b_c_d_e_f_g_h_i_j", SanitizeOptions{Windows: true}},
		{"reserved name", "CON", "_CON", SanitizeOptions{Windows: true}},
		{"trailing dot and space", "title.  ", "title", SanitizeOptions{}},
		{"control chars", "a\x00b\nc", "ab c", SanitizeOptions{}},
		{"ascii only", "café video", "caf_video", SanitizeOptions{ASCIIOnly: true}},
		{"unicode kept", "café_video", "café_video", SanitizeOptions{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := SanitizeFilename(tc.in, tc.opts)
			if got != tc.want {
				t.Fatalf("SanitizeFilename(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestSanitizeFilenameLength(t *testing.T) {
	t.Parallel()
	got := SanitizeFilename(strings.Repeat("a", 250)+".mp4", SanitizeOptions{MaxBytes: 20})
	if len(got) > 20 {
		t.Fatalf("len = %d, want <= 20: %q", len(got), got)
	}
	if !strings.HasSuffix(got, ".mp4") {
		t.Fatalf("extension lost: %q", got)
	}
}

func FuzzRender(f *testing.F) {
	f.Add("%(title)s.%(ext)s", "hello")
	f.Fuzz(func(t *testing.T, tmpl, title string) {
		_, _ = Render(tmpl, map[string]any{"title": title})
		_ = SanitizeFilename(tmpl, SanitizeOptions{})
	})
}
