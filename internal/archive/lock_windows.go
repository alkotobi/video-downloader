//go:build windows

package archive

import "os"

// lockFile is a no-op on Windows because a stdlib-only package cannot call
// LockFileEx. Cross-process locking is therefore not provided on Windows.
func lockFile(_ *os.File) error {
	return nil
}

// unlockFile is the no-op counterpart of lockFile on Windows.
func unlockFile(_ *os.File) error {
	return nil
}
