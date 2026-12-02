// This file contains the platform-neutral part of the native folder picker:
// output trimming and cancellation detection. The platform files supply the
// actual dialog command.

package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// folderCmd runs the platform folder dialog and returns its captured stdout.
type folderCmd func(context.Context) ([]byte, error)

// pickFolderWith runs the chooser and normalizes its result: a trailing newline
// is trimmed, an empty selection is treated as cancel, and a dialog cancel exit
// is reported as ("", nil). Other failures are wrapped.
func pickFolderWith(ctx context.Context, run folderCmd) (string, error) {
	out, err := run(ctx)
	if err != nil {
		if folderDialogCanceled(err) {
			return "", nil
		}
		return "", fmt.Errorf("choose folder: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// folderDialogCanceled reports whether err is the platform's "user cancelled"
// dialog result. macOS osascript exits 1 and prints -128 when the user cancels.
func folderDialogCanceled(err error) bool {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return false
	}
	msg := strings.ToLower(string(exit.Stderr))
	return strings.Contains(msg, "-128") || strings.Contains(msg, "cancel")
}
