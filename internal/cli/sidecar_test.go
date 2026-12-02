package cli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"mdl/internal/core"
	"mdl/internal/httpx"
)

func TestWriteSidecarsAll(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("/thumb.jpg", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("JPEG-bytes"))
	})
	mux.HandleFunc("/en/vtt", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("WEBVTT"))
	})
	mux.HandleFunc("/auto/vtt", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("AUTO"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	client, err := httpx.New(httpx.Config{MaxRetries: 0})
	if err != nil {
		t.Fatalf("httpx.New = %v", err)
	}

	dir := t.TempDir()
	mediaPath := filepath.Join(dir, "clip.mp4")
	info := &core.MediaInfo{
		ID:          "abc123",
		Extractor:   "direct",
		Title:       "Clip",
		Description: "A great clip",
		Thumbnails:  []core.Thumbnail{{URL: srv.URL + "/thumb.jpg", Width: 1920, Height: 1080}},
		Subtitles: map[string][]core.Subtitle{
			"en":   {{Lang: "en", Ext: "vtt", URL: srv.URL + "/en/vtt"}},
			"auto": {{Lang: "auto", Ext: "vtt", URL: srv.URL + "/auto/vtt", Auto: true}},
		},
		Formats: []core.Format{{ID: "direct", URL: "http://x", Protocol: core.ProtoHTTPS, Type: core.MediaVideoAudio, Ext: "mp4"}},
	}
	o := core.DefaultOptions()
	o.WriteInfoJSON = true
	o.WriteDescription = true
	o.WriteThumbnail = true
	o.WriteSubs = true
	o.WriteAutoSubs = true
	o.SubLangs = "all"
	if err := writeSidecars(context.Background(), info, &o, client, mediaPath); err != nil {
		t.Fatalf("writeSidecars = %v", err)
	}

	checks := []string{
		"clip.info.json",
		"clip.description",
		"clip.thumb.jpg",
		"clip.subtitles/en.vtt",
		"clip.subtitles/auto.vtt",
	}
	for _, c := range checks {
		p := filepath.Join(dir, c)
		if _, err := os.Stat(p); err != nil {
			t.Errorf("expected sidecar %s to exist: %v", c, err)
		}
	}
}

func TestWriteSidecarsNoOverwrite(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	mediaPath := filepath.Join(dir, "clip.mp4")
	info := &core.MediaInfo{ID: "x", Extractor: "direct", Title: "C", Description: "d"}
	o := core.DefaultOptions()
	o.WriteInfoJSON = true
	o.WriteDescription = true
	// Pre-create the sidecar files.
	if err := os.WriteFile(mediaPath+".info.json", []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mediaPath+".description", []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	client, err := httpx.New(httpx.Config{MaxRetries: 0})
	if err != nil {
		t.Fatalf("httpx.New = %v", err)
	}
	if err := writeSidecars(context.Background(), info, &o, client, mediaPath); err != nil {
		t.Fatalf("writeSidecars = %v", err)
	}
	data, err := os.ReadFile(mediaPath + ".description")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "old" {
		t.Errorf("description = %q, want %q (should not overwrite)", string(data), "old")
	}
}
