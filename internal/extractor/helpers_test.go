package extractor

import (
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
)

func TestParseDuration(t *testing.T) {
	t.Parallel()
	cases := map[string]time.Duration{
		"1:23:45":    1*time.Hour + 23*time.Minute + 45*time.Second,
		"2:03":       2*time.Minute + 3*time.Second,
		"PT1H23M45S": 1*time.Hour + 23*time.Minute + 45*time.Second,
		"5025":       5025 * time.Second,
		"":           0,
	}
	for in, want := range cases {
		got := ParseDuration(in)
		if got != want {
			t.Errorf("ParseDuration(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestParseDate(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"2024-01-02":        "20240102",
		"Jan 2, 2024":       "20240102",
		"20240102":          "20240102",
		"2024-01-02T10:00Z": "20240102",
	}
	for in, want := range cases {
		if got := ParseDate(in); got != want {
			t.Errorf("ParseDate(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSizeFromString(t *testing.T) {
	t.Parallel()
	cases := map[string]int64{
		"12.3 MB": 12*1024*1024 + 314572,
		"1.5 GiB": 1610612736,
		"2048":    2048,
		"":        0,
	}
	for in, want := range cases {
		got := SizeFromString(in)
		if got < want-1024 || got > want+1024 {
			t.Errorf("SizeFromString(%q) = %d, want ~%d", in, got, want)
		}
	}
}

func TestStringHelpers(t *testing.T) {
	t.Parallel()
	if got, ok := SearchRegex(`id=(\d+)`, "x?id=42", 1); !ok || got != "42" {
		t.Errorf("SearchRegex = %q, %v", got, ok)
	}
	if got := AbsURL("https://example.com/a/b", "../c.mp4"); got != "https://example.com/c.mp4" {
		t.Errorf("AbsURL = %q", got)
	}
	if got := CleanHTMLText("&amp; hello &#32; world "); got != "& hello world" {
		t.Errorf("CleanHTMLText = %q", got)
	}
	if got := UnescapeJSONString(`a\/b\u0025c`); got != "a/b%c" {
		t.Errorf("UnescapeJSONString = %q", got)
	}
}

func TestParseJSONFromHTML(t *testing.T) {
	t.Parallel()
	html := `<script>var data = {"title":"x","nested":{"a":[1,2]}};</script>`
	got, err := ParseJSONFromHTML(html, "var data = ")
	if err != nil {
		t.Fatalf("ParseJSONFromHTML = %v", err)
	}
	if got.Get("title").String() != "x" || len(got.Get("nested.a").Array()) != 2 {
		t.Fatalf("unexpected JSON: %s", got.Raw)
	}
	if _, err := ParseJSONFromHTML("<p>none</p>", "var data = "); err == nil {
		t.Fatal("missing JSON marker should error")
	}
}

func TestOGMeta(t *testing.T) {
	t.Parallel()
	html := `<meta property="og:video:url" content="https://example.com/v.mp4">`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	if got := OGMeta(doc, "og:video:url"); got != "https://example.com/v.mp4" {
		t.Fatalf("OGMeta = %q", got)
	}
}
