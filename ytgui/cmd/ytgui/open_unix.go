//go:build unix

// This file provides the unix/macOS implementation of the file and URL openers
// used by the app.* bridge handlers.
package main

import (
	"context"
	"os/exec"
)

// openURLInBrowser opens a URL in the system default browser via `open`.
func openURLInBrowser(url string) error {
	return openCmd("open", url)
}

// openPath opens a file or folder in the system default application. macOS uses
// `open`; the same `open` helper exists. This is platform-specific.
func openPath(path string) error {
	return openCmd("open", path)
}

// revealPath selects a file in the macOS Finder. On other unix systems this
// inherits the same platform limitation as openPath.
func revealPath(path string) error {
	return exec.CommandContext(context.Background(), "open", "-R", path).Run()
}

// openCmd launches a fixed opener binary with one argument. No shell, so a
// crafted path cannot inject flags.
func openCmd(bin, arg string) error {
	return exec.CommandContext(context.Background(), bin, arg).Run()
}
