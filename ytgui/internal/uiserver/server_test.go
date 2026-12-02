package uiserver

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"
)

// TestServesIndex starts a server over a temp static dir and confirms the index
// document is reachable and the loopback URL is well-formed.
func TestServesIndex(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/index.html", []byte("<html>hi</html>"), 0o644); err != nil {
		t.Fatal(err)
	}

	s, err := Start(os.DirFS(dir), 0)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = s.Close(ctx)
	}()

	if s.URL() == "" || s.IndexURL() == "" {
		t.Fatalf("bad url %q / index %q", s.URL(), s.IndexURL())
	}

	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(s.IndexURL())
	if err != nil {
		t.Fatalf("GET %s: %v", s.IndexURL(), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
}

func TestNilClose(t *testing.T) {
	var s *Server
	if err := s.Close(context.Background()); err != nil {
		t.Fatalf("nil Close: %v", err)
	}
}
