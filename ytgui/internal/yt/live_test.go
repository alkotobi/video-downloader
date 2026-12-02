package yt

import (
	"context"
	"os"
	"testing"
	"time"
)

// These tests exercise the real yt-dlp binary and hit the network, so they are
// skipped unless YTGUI_LIVE=1 is set. They are excluded from default `make test`
// runs which require no network.

func TestLiveVersion(t *testing.T) {
	if os.Getenv("YTGUI_LIVE") != "1" {
		t.Skip("set YTGUI_LIVE=1 to run live tests")
	}
	cfg := Config{}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	v, err := cfg.Version(ctx)
	if err != nil {
		t.Fatalf("version: %v", err)
	}
	if v == "" {
		t.Error("empty version string")
	}
}

func TestLiveDownload(t *testing.T) {
	if os.Getenv("YTGUI_LIVE") != "1" {
		t.Skip("set YTGUI_LIVE=1 to run live tests")
	}
	dir := t.TempDir()
	cfg := Config{DataDir: dir}
	c := New(cfg)

	// Use a short creative-commons video; keep the URL stable for the test to
	// be runnable, the actual run still hits the network so it is gated.
	req := DownloadRequest{URL: "https://www.youtube.com/watch?v=BaW_jenozKc", Format: "bestaudio/best", Playlist: boolPtr(false)}
	sinkDone := make(chan string, 1) // final status string
	sink := func(p Progress) {
		if p.Done {
			sinkDone <- p.Status
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	job, err := c.Download(ctx, req, dir+"/out", "%(title)s.%(ext)s", sink)
	if err != nil {
		t.Fatalf("download: %v", err)
	}

	select {
	case status := <-sinkDone:
		if status != "done" {
			t.Fatalf("final status = %q, want done", status)
		}
	case <-time.After(45 * time.Second):
		job.Cancel()
		t.Fatal("download did not finish in time")
	}
}
