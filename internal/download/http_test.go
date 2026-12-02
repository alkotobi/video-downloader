package download_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdl/internal/core"
	"mdl/internal/download"
	"mdl/internal/httpx"
)

type recordingSink struct {
	started int64
	done    int64
	finish  error
}

func (s *recordingSink) Start(total int64, label string)                       { s.started = total }
func (s *recordingSink) Progress(done int64, speed float64, eta time.Duration) { s.done = done }
func (s *recordingSink) Finish(err error)                                      { s.finish = err }

func newClient(t *testing.T) *httpx.Client {
	t.Helper()
	c, err := httpx.New(httpx.Config{MaxRetries: 0})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestHTTPDownload(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "5")
		if r.Method == http.MethodHead {
			w.Header().Set("Accept-Ranges", "bytes")
			return
		}
		_, _ = w.Write([]byte("hello"))
	}))
	defer srv.Close()
	dir := t.TempDir()
	dst := filepath.Join(dir, "out.mp4")
	f := &core.Format{ID: "hd", URL: srv.URL, Protocol: core.ProtoHTTPS, Type: core.MediaVideoAudio}
	sink := &recordingSink{}
	d := download.NewHTTP(newClient(t), download.HTTPConfig{})
	size, err := d.Download(context.Background(), f, dst, sink)
	if err != nil {
		t.Fatalf("Download = %v", err)
	}
	if size != 5 || sink.started != 5 {
		t.Fatalf("size=%d started=%d", size, sink.started)
	}
	data, err := os.ReadFile(dst)
	if err != nil || string(data) != "hello" {
		t.Fatalf("file = %q, %v", data, err)
	}
	if _, err := os.Stat(dst + ".part"); !os.IsNotExist(err) {
		t.Fatalf(".part file left behind: %v", err)
	}
}

func TestHTTPDownloadResume(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.Header().Set("Accept-Ranges", "bytes")
			w.Header().Set("Content-Length", "5")
			return
		}
		if r.Header.Get("Range") != "bytes=2-" {
			t.Errorf("Range = %q, want bytes=2-", r.Header.Get("Range"))
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("Content-Range", "bytes 2-4/5")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte("llo"))
	}))
	defer srv.Close()
	dir := t.TempDir()
	dst := filepath.Join(dir, "out.mp4")
	if err := os.WriteFile(dst+".part", []byte("he"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := &core.Format{ID: "hd", URL: srv.URL, Protocol: core.ProtoHTTPS, Type: core.MediaVideoAudio}
	d := download.NewHTTP(newClient(t), download.HTTPConfig{})
	size, err := d.Download(context.Background(), f, dst, download.NopSink{})
	if err != nil || size != 5 {
		t.Fatalf("Download = %d, %v", size, err)
	}
	data, _ := os.ReadFile(dst)
	if string(data) != "hello" {
		t.Fatalf("file = %q", data)
	}
}

func TestHTTPDownloadRejectsIncomplete(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write([]byte("short"))
	}))
	defer srv.Close()
	dir := t.TempDir()
	f := &core.Format{ID: "hd", URL: srv.URL, Protocol: core.ProtoHTTPS, Type: core.MediaVideoAudio}
	d := download.NewHTTP(newClient(t), download.HTTPConfig{})
	_, err := d.Download(context.Background(), f, filepath.Join(dir, "out.mp4"), download.NopSink{})
	if err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("Download = %v, want incomplete error", err)
	}
}
