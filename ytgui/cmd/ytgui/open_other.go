//go:build !unix

// This file provides a no-op implementation of the file and URL openers for
// non-unix platforms (windows). Native GUI opening on Windows/Linux is out of
// scope for v1; the UI still works, it just cannot launch the system opener.
package main

import "fmt"

// openURLInBrowser is a no-op on non-unix platforms.
func openURLInBrowser(url string) error {
	return notSupportedErr
}

// openPath is a no-op on non-unix platforms.
func openPath(path string) error {
	return notSupportedErr
}

// revealPath is a no-op on non-unix platforms.
func revealPath(path string) error {
	return notSupportedErr
}

var notSupportedErr = fmt.Errorf("file open not supported on this platform")
