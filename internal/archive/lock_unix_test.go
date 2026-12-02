//go:build !windows

package archive

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLockFileErrors(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "archive.txt")
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("Close() on test file error = %v", err)
	}
	if err := lockFile(file); err == nil {
		t.Error("lockFile() of a closed file = nil, want error")
	}
	if err := unlockFile(file); err == nil {
		t.Error("unlockFile() of a closed file = nil, want error")
	}
}
