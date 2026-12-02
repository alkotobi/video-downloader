package archive

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	archiveFileMode = 0o600
	archiveDirMode  = 0o755
)

// Archive records completed downloads and coordinates writers with an advisory lock.
// Its methods are safe for concurrent use by multiple goroutines.
type Archive struct {
	mu      sync.Mutex
	file    *os.File
	entries map[string]struct{}
	closed  bool
}

// Open opens or creates the archive at path, creates missing parent directories,
// acquires an advisory lock, and loads existing "<extractor> <id>" entries.
// The lock is held until Close is called.
func Open(path string) (*Archive, error) {
	if err := os.MkdirAll(filepath.Dir(path), archiveDirMode); err != nil {
		return nil, fmt.Errorf("create archive directory for %q: %w", path, err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, archiveFileMode)
	if err != nil {
		return nil, fmt.Errorf("open archive %q: %w", path, err)
	}
	if err := lockFile(file); err != nil {
		cause := fmt.Errorf("lock archive %q: %w", path, err)
		return nil, closeOnFailure(path, file, false, cause)
	}
	entries, err := loadEntries(file)
	if err != nil {
		cause := fmt.Errorf("load archive %q: %w", path, err)
		return nil, closeOnFailure(path, file, true, cause)
	}
	return &Archive{file: file, entries: entries}, nil
}

// Has reports whether extractor/id is recorded in the archive.
// It is safe for concurrent use and still reads the loaded entries after Close.
func (a *Archive) Has(extractor, id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, ok := a.entries[entryKey(extractor, id)]
	return ok
}

// Add records extractor/id with a single append and a sync.
// Duplicate entries are a no-op. It returns an error if the archive is closed,
// the append is short, or the write or sync fails.
func (a *Archive) Add(extractor, id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return fmt.Errorf("add %q: archive is closed", entryKey(extractor, id))
	}
	key := entryKey(extractor, id)
	if _, ok := a.entries[key]; ok {
		return nil
	}
	line := []byte(extractor + " " + id + "\n")
	written, err := a.file.Write(line)
	if err != nil {
		return fmt.Errorf("write archive entry %q: %w", key, err)
	}
	if written != len(line) {
		return fmt.Errorf("write archive entry %q: %w", key, io.ErrShortWrite)
	}
	if err := a.file.Sync(); err != nil {
		return fmt.Errorf("sync archive after entry %q: %w", key, err)
	}
	a.entries[key] = struct{}{}
	return nil
}

// Close releases the advisory lock and closes the archive file.
// It is idempotent: subsequent calls return nil.
func (a *Archive) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return nil
	}
	a.closed = true
	var errs []error
	if err := unlockFile(a.file); err != nil {
		errs = append(errs, fmt.Errorf("unlock archive: %w", err))
	}
	if err := a.file.Close(); err != nil {
		errs = append(errs, fmt.Errorf("close archive: %w", err))
	}
	return errors.Join(errs...)
}

func loadEntries(file *os.File) (map[string]struct{}, error) {
	entries := make(map[string]struct{})
	reader := bufio.NewReader(file)
	for {
		line, err := reader.ReadString('\n')
		addEntryLine(entries, line)
		if errors.Is(err, io.EOF) {
			return entries, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read archive line: %w", err)
		}
	}
}

func addEntryLine(entries map[string]struct{}, line string) {
	fields := strings.Fields(line)
	if len(fields) != 2 {
		return
	}
	entries[entryKey(fields[0], fields[1])] = struct{}{}
}

func entryKey(extractor, id string) string {
	return extractor + " " + id
}

func closeOnFailure(path string, file *os.File, locked bool, cause error) error {
	errs := []error{cause}
	if locked {
		if err := unlockFile(file); err != nil {
			errs = append(errs, fmt.Errorf("unlock archive %q: %w", path, err))
		}
	}
	if err := file.Close(); err != nil {
		errs = append(errs, fmt.Errorf("close archive %q: %w", path, err))
	}
	return errors.Join(errs...)
}
