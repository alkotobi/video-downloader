package extractors

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdl/internal/core"
	"mdl/internal/extractor"
	"mdl/internal/httpx"
)

func TestGenericHTMLExtract(t *testing.T) {
	t.Parallel()
	page, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "generic_html", "og_video", "page.html"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(page)
	}))
	defer srv.Close()
	client, err := httpx.New(httpx.Config{})
	if err != nil {
		t.Fatal(err)
	}
	e := &genericHTML{}
	result, err := e.Extract(context.Background(), srv.URL, &extractor.Deps{HTTP: client})
	if err != nil {
		t.Fatalf("Extract = %v", err)
	}
	info := result.Single
	if err := info.Validate(); err != nil {
		t.Fatalf("Validate = %v", err)
	}
	if info.Title != "Sample Video" {
		t.Errorf("Title = %q", info.Title)
	}
	found := false
	for _, f := range info.Formats {
		if strings.Contains(f.URL, "sample.mp4") {
			found = true
		}
	}
	if !found {
		t.Fatalf("formats = %+v, want og:video URL", info.Formats)
	}
}

func TestGenericHTMLNoMedia(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html><body>nothing here</body></html>"))
	}))
	defer srv.Close()
	client, _ := httpx.New(httpx.Config{})
	_, err := (&genericHTML{}).Extract(context.Background(), srv.URL, &extractor.Deps{HTTP: client})
	if err == nil {
		t.Fatal("Extract(page without media) = nil, want error")
	}
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Extract error = %v, want ErrNotFound", err)
	}
}
