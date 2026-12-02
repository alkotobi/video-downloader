package cli_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"mdl/internal/cli"
	"mdl/internal/core"
)

func TestDownloadDirectURL(t *testing.T) {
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
	opts := core.DefaultOptions()
	opts.Output = filepath.Join(dir, "%(title)s.%(ext)s")
	var out, errOut bytes.Buffer
	cmd := cli.NewRootCommand(&opts, &out, &errOut)
	cmd.SetArgs([]string{srv.URL + "/clip.mp4"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute = %v, stderr: %s", err, errOut.String())
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("dir entries = %v, %v", entries, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, entries[0].Name()))
	if err != nil || string(data) != "hello" {
		t.Fatalf("downloaded = %q, %v", data, err)
	}
}

func TestDownloadArchiveSkips(t *testing.T) {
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
	archivePath := filepath.Join(dir, "archive.txt")
	opts := core.DefaultOptions()
	opts.Output = filepath.Join(dir, "%(title)s.%(ext)s")
	opts.DownloadArchive = archivePath
	var out, errOut bytes.Buffer
	cmd := cli.NewRootCommand(&opts, &out, &errOut)
	cmd.SetArgs([]string{srv.URL + "/clip.mp4"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("first run = %v, stderr: %s", err, errOut.String())
	}
	data, err := os.ReadFile(archivePath)
	if err != nil || len(data) == 0 {
		t.Fatalf("archive not written: %v\n%s", err, string(data))
	}
	// Second run against the same archive should skip the already-recorded item.
	var out2, errOut2 bytes.Buffer
	opts2 := core.DefaultOptions()
	opts2.Output = opts.Output
	opts2.DownloadArchive = archivePath
	cmd2 := cli.NewRootCommand(&opts2, &out2, &errOut2)
	cmd2.SetArgs([]string{srv.URL + "/clip.mp4"})
	if err := cmd2.Execute(); err != nil {
		t.Fatalf("second run = %v, stderr: %s", err, errOut2.String())
	}
	if !bytes.Contains(errOut2.Bytes(), []byte("already been recorded in the archive")) {
		t.Fatalf("second run stderr = %q, want archive skip notice", errOut2.String())
	}
}

func TestIgnoreErrorsExitCode(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	opts := core.DefaultOptions()
	opts.IgnoreErrors = true
	opts.Retries = 1
	var out, errOut bytes.Buffer
	cmd := cli.NewRootCommand(&opts, &out, &errOut)
	cmd.SetArgs([]string{srv.URL + "/clip.mp4"})
	err := cmd.Execute()
	if err == nil {
		t.Fatalf("expected a batch error, got nil; stderr: %s", errOut.String())
	}
	if got := core.ExitCode(err); got != 3 {
		t.Fatalf("ExitCode = %d, want 3 (masked item failure)", got)
	}
}

func TestBreakOnExisting(t *testing.T) {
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
	archivePath := filepath.Join(dir, "archive.txt")
	first := srv.URL + "/clip.mp4"
	second := srv.URL + "/other.mp4"
	// First run records clip.mp4 in the archive.
	opts := core.DefaultOptions()
	opts.Output = filepath.Join(dir, "%(title)s.%(ext)s")
	opts.DownloadArchive = archivePath
	var out, errOut bytes.Buffer
	cmd := cli.NewRootCommand(&opts, &out, &errOut)
	cmd.SetArgs([]string{first})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("first run = %v, stderr: %s", err, errOut.String())
	}
	// Second run with --break-on-existing stops at the recorded clip.mp4.
	opts2 := core.DefaultOptions()
	opts2.Output = opts.Output
	opts2.DownloadArchive = archivePath
	opts2.BreakOnExisting = true
	var out2, errOut2 bytes.Buffer
	cmd2 := cli.NewRootCommand(&opts2, &out2, &errOut2)
	cmd2.SetArgs([]string{first, second})
	if err := cmd2.Execute(); err != nil {
		t.Fatalf("second run = %v, stderr: %s", err, errOut2.String())
	}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if entry.Name() == "other.mp4" {
			t.Fatalf("other.mp4 was downloaded; --break-on-existing should have stopped the run")
		}
	}
}

func TestDownloadInfoJSONSidecar(t *testing.T) {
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
	opts := core.DefaultOptions()
	opts.Output = filepath.Join(dir, "%(title)s.%(ext)s")
	opts.WriteInfoJSON = true
	var out, errOut bytes.Buffer
	cmd := cli.NewRootCommand(&opts, &out, &errOut)
	cmd.SetArgs([]string{srv.URL + "/clip.mp4"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute = %v, stderr: %s", err, errOut.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "clip.mp4.info.json")); err != nil {
		t.Fatalf("expected clip.mp4.info.json sidecar: %v", err)
	}
}

func TestListFormats(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "5")
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write([]byte("hello"))
	}))
	defer srv.Close()
	opts := core.DefaultOptions()
	opts.ListFormats = true
	var out, errOut bytes.Buffer
	cmd := cli.NewRootCommand(&opts, &out, &errOut)
	cmd.SetArgs([]string{srv.URL + "/clip.mp4"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute = %v, stderr: %s", err, errOut.String())
	}
	if !bytes.Contains(out.Bytes(), []byte("PROTO")) {
		t.Fatalf("-F output = %q", out.String())
	}
}
