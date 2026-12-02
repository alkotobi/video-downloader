//go:build darwin

// This file supplies the macOS native folder chooser used by the app.pickFolder
// bridge handler.

package main

import (
	"context"
	"os/exec"
)

// chooseFolderScript asks Finder for a folder and prints its POSIX path.
const chooseFolderScript = `POSIX path of (choose folder with prompt "Choose where downloads are saved")`

// pickFolder shows the native macOS folder chooser. It returns ("", nil) when
// the user cancels.
func pickFolder(ctx context.Context) (string, error) {
	return pickFolderWith(ctx, func(ctx context.Context) ([]byte, error) {
		return exec.CommandContext(ctx, "osascript", "-e", chooseFolderScript).Output()
	})
}
