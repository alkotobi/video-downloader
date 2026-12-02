package archive

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestPersistenceAcrossReopen(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "nested", "archive.txt")

	first := openArchive(t, path)
	if first.Has("youtube", "abc123") {
		t.Fatal("Has() = true before Add")
	}
	if err := first.Add("youtube", "abc123"); err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	if !first.Has("youtube", "abc123") {
		t.Fatal("Has() = false after Add")
	}
	closeArchive(t, first)

	second := openArchive(t, path)
	if !second.Has("youtube", "abc123") {
		t.Fatal("Has() = false after reopen")
	}
	closeArchive(t, second)

	if got, want := strings.Join(archiveLines(t, path), "\n"), "youtube abc123"; got != want {
		t.Fatalf("archive lines = %q, want %q", got, want)
	}
}

func TestDuplicateAddWritesOneLine(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "archive.txt")

	archive := openArchive(t, path)
	if err := archive.Add("site", "id"); err != nil {
		t.Fatalf("first Add() error = %v", err)
	}
	if err := archive.Add("site", "id"); err != nil {
		t.Fatalf("duplicate Add() error = %v", err)
	}
	closeArchive(t, archive)

	if got, want := strings.Join(archiveLines(t, path), "\n"), "site id"; got != want {
		t.Fatalf("archive lines = %q, want %q", got, want)
	}
}

func TestConcurrentAdd(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "archive.txt")
	archive := openArchive(t, path)

	const workers = 16
	var group sync.WaitGroup
	errs := make(chan error, workers*2)
	for worker := 0; worker < workers; worker++ {
		group.Add(1)
		go func(worker int) {
			defer group.Done()
			if err := archive.Add("shared", "id"); err != nil {
				errs <- fmt.Errorf("shared Add() error = %w", err)
				return
			}
			id := fmt.Sprintf("id-%02d", worker)
			if err := archive.Add("site", id); err != nil {
				errs <- fmt.Errorf("Add(%q) error = %w", id, err)
			}
		}(worker)
	}
	group.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	closeArchive(t, archive)

	lines := archiveLines(t, path)
	if want := workers + 1; len(lines) != want {
		t.Fatalf("archive has %d lines, want %d: %q", len(lines), want, lines)
	}
	seen := make(map[string]struct{}, len(lines))
	for _, line := range lines {
		if _, ok := seen[line]; ok {
			t.Errorf("duplicate archive line %q", line)
		}
		seen[line] = struct{}{}
	}
	for worker := 0; worker < workers; worker++ {
		want := "site " + fmt.Sprintf("id-%02d", worker)
		if _, ok := seen[want]; !ok {
			t.Errorf("archive missing line %q", want)
		}
	}
	if _, ok := seen["shared id"]; !ok {
		t.Error("archive missing line \"shared id\"")
	}
}

func TestMalformedAndBlankLinesIgnored(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "archive.txt")
	initial := "\n   \nnot-an-entry\nsite \nvalid id\nthird id extra\n"
	if err := os.WriteFile(path, []byte(initial), archiveFileMode); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	archive := openArchive(t, path)
	if !archive.Has("valid", "id") {
		t.Error("Has(valid id) = false")
	}
	if archive.Has("not-an-entry", "") {
		t.Error("Has(not-an-entry) = true")
	}
	if archive.Has("site", "") {
		t.Error("Has(site with empty id) = true")
	}
	if archive.Has("third", "id extra") {
		t.Error("Has(third id extra) = true")
	}
	if err := archive.Add("new", "entry"); err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	closeArchive(t, archive)

	want := initial + "new entry\n"
	if got := string(mustReadFile(t, path)); got != want {
		t.Fatalf("archive = %q, want %q", got, want)
	}
}

func TestCloseIdempotent(t *testing.T) {
	t.Parallel()
	archive := openArchive(t, filepath.Join(t.TempDir(), "archive.txt"))
	if err := archive.Close(); err != nil {
		t.Fatalf("first Close() error = %v", err)
	}
	if err := archive.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
	if err := archive.Add("site", "id"); err == nil {
		t.Fatal("Add() after Close() = nil, want error")
	}
}

func TestOpenErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	filePath := filepath.Join(dir, "not-a-dir")
	if err := os.WriteFile(filePath, []byte("x"), archiveFileMode); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	cases := []struct {
		name string
		path string
	}{
		{"parent is a file", filepath.Join(filePath, "archive.txt")},
		{"path is a directory", dir},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := Open(tc.path); err == nil {
				t.Fatalf("Open(%q) = nil, want error", tc.path)
			}
		})
	}
}

func TestAddWriteError(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "archive.txt")
	file, err := os.OpenFile(path, os.O_RDONLY|os.O_CREATE, archiveFileMode)
	if err != nil {
		t.Fatalf("OpenFile() error = %v", err)
	}
	archive := &Archive{file: file, entries: make(map[string]struct{})}
	if err := archive.Add("site", "id"); err == nil {
		t.Fatal("Add() to a read-only file = nil, want error")
	}
	closeArchive(t, archive)
}

func TestCloseReportsErrors(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "archive.txt")
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("Close() on test file error = %v", err)
	}
	archive := &Archive{file: file, entries: make(map[string]struct{})}
	if err := archive.Close(); err == nil {
		t.Fatal("Close() of a closed file = nil, want error")
	}
	if err := archive.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
}

func TestCloseOnFailureReportsErrors(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "archive.txt")
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("Close() on test file error = %v", err)
	}
	cause := errors.New("cause")
	got := closeOnFailure(path, file, true, cause)
	if !errors.Is(got, cause) {
		t.Fatalf("closeOnFailure() = %v, want cause", got)
	}
	if !strings.Contains(got.Error(), "close archive") {
		t.Errorf("closeOnFailure() = %q, want close error detail", got)
	}
}

func openArchive(t *testing.T, path string) *Archive {
	t.Helper()
	archive, err := Open(path)
	if err != nil {
		t.Fatalf("Open(%q) error = %v", path, err)
	}
	return archive
}

func closeArchive(t *testing.T, archive *Archive) {
	t.Helper()
	if err := archive.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}

func archiveLines(t *testing.T, path string) []string {
	t.Helper()
	data := mustReadFile(t, path)
	text := string(data)
	if text == "" {
		return nil
	}
	if !strings.HasSuffix(text, "\n") {
		t.Fatalf("archive %q does not end with a newline", text)
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", path, err)
	}
	return data
}
