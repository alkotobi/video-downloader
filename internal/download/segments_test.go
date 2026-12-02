package download

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"mdl/internal/core"
	"mdl/internal/httpx"
)

func segmentClient(t *testing.T) *httpx.Client {
	t.Helper()
	client, err := httpx.New(httpx.Config{MaxRetries: 0})
	if err != nil {
		t.Fatalf("httpx.New = %v", err)
	}
	return client
}

func TestSegmentDownloaderPreservesOrder(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, r.URL.Path[1:])
	}))
	defer server.Close()
	format := &core.Format{
		ID: "hls", URL: server.URL,
		Segments: []core.Segment{
			{URL: server.URL + "/a", Index: 0},
			{URL: server.URL + "/b", Index: 1},
			{URL: server.URL + "/c", Index: 2},
		},
	}
	dst := filepath.Join(t.TempDir(), "out.mp4")
	d := NewSegments(segmentClient(t), SegmentConfig{Workers: 3})
	size, err := d.Download(context.Background(), format, dst, NopSink{})
	if err != nil {
		t.Fatalf("Download = %v", err)
	}
	if size != 3 {
		t.Fatalf("size = %d, want 3", size)
	}
	data, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "abc" {
		t.Fatalf("output = %q, want abc", data)
	}
}

func TestSegmentDownloaderByteRange(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Range"); got != "bytes=5-7" {
			t.Errorf("Range = %q, want bytes=5-7", got)
		}
		fmt.Fprint(w, "567")
	}))
	defer server.Close()
	format := &core.Format{
		ID: "dash", URL: server.URL,
		Segments: []core.Segment{{URL: server.URL + "/seg", Index: 1, ByteRange: &core.ByteRange{Offset: 5, Length: 3}}},
	}
	dst := filepath.Join(t.TempDir(), "out.mp4")
	d := NewSegments(segmentClient(t), SegmentConfig{Workers: 1})
	if _, err := d.Download(context.Background(), format, dst, NopSink{}); err != nil {
		t.Fatalf("Download = %v", err)
	}
	data, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "567" {
		t.Fatalf("output = %q, want 567", data)
	}
}

func TestSegmentDownloaderAES128(t *testing.T) {
	t.Parallel()
	key := []byte("0123456789abcdef")
	iv := []byte("fedcba9876543210")
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	plaintext := []byte("0123456789abcdef")
	padded := append(append([]byte{}, plaintext...), bytes.Repeat([]byte{0x10}, 16)...)
	encrypted := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(encrypted, padded)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/key":
			w.Write(key)
		case "/seg":
			w.Write(encrypted)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	format := &core.Format{
		ID: "hls", URL: server.URL,
		Segments:   []core.Segment{{URL: server.URL + "/seg", Index: 1}},
		Encryption: &core.Encryption{Method: "AES-128", KeyURL: server.URL + "/key", IV: iv},
	}
	dst := filepath.Join(t.TempDir(), "out.mp4")
	d := NewSegments(segmentClient(t), SegmentConfig{Workers: 2})
	if _, err := d.Download(context.Background(), format, dst, NopSink{}); err != nil {
		t.Fatalf("Download = %v", err)
	}
	data, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(plaintext) {
		t.Fatalf("output = %q, want %q", data, plaintext)
	}
}

func TestSegmentDownloaderRejectsDRM(t *testing.T) {
	t.Parallel()
	format := &core.Format{ID: "hls", URL: "https://example.com", Segments: []core.Segment{{URL: "https://example.com/s"}}, Encryption: &core.Encryption{Method: "SAMPLE-AES"}}
	d := NewSegments(segmentClient(t), SegmentConfig{})
	_, err := d.Download(context.Background(), format, filepath.Join(t.TempDir(), "out.mp4"), NopSink{})
	if !errors.Is(err, core.ErrDRM) {
		t.Fatalf("Download = %v, want ErrDRM", err)
	}
}
