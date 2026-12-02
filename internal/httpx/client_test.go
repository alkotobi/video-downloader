package httpx_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"mdl/internal/httpx"
)

func TestClientRetriesAndAppliesHeaders(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if r.Header.Get("X-Test") != "yes" {
			t.Errorf("missing injected header: %v", r.Header)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	c, err := httpx.New(httpx.Config{
		MaxRetries: 2,
		Sleep:      func(context.Context, time.Duration) error { return nil },
		Headers:    map[string]string{"X-Test": "yes"},
	})
	if err != nil {
		t.Fatalf("New = %v", err)
	}
	body, err := c.GetString(context.Background(), srv.URL)
	if err != nil || body != "ok" {
		t.Fatalf("GetString = %q, %v", body, err)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls = %d, want 2", calls.Load())
	}
}

func TestGetJSON(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"title":"hello"}`))
	}))
	defer srv.Close()
	c, err := httpx.New(httpx.Config{Sleep: func(context.Context, time.Duration) error { return nil }})
	if err != nil {
		t.Fatal(err)
	}
	var out struct{ Title string }
	if err := c.GetJSON(context.Background(), srv.URL, &out); err != nil {
		t.Fatal(err)
	}
	if out.Title != "hello" {
		t.Fatalf("Title = %q", out.Title)
	}
}

func TestResolveRedirect(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/start" {
			http.Redirect(w, r, "/final", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte("done"))
	}))
	defer srv.Close()
	c, _ := httpx.New(httpx.Config{Sleep: func(context.Context, time.Duration) error { return nil }})
	got, err := c.ResolveRedirect(context.Background(), srv.URL+"/start")
	if err != nil || !strings.HasSuffix(got, "/final") {
		t.Fatalf("ResolveRedirect = %q, %v", got, err)
	}
}

func TestStreamRange(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "bytes=2-4" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Range", "bytes 2-4/10")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte("cde"))
	}))
	defer srv.Close()
	c, _ := httpx.New(httpx.Config{Sleep: func(context.Context, time.Duration) error { return nil }})
	resp, err := c.Stream(context.Background(), srv.URL, &httpx.ByteRange{Offset: 2, Length: 3})
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}
