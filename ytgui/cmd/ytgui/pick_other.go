//go:build !darwin

// This file provides the folder-picker fallback for platforms where the native
// chooser is out of scope for v1.

package main

import (
	"context"
	"fmt"
)

// pickFolder reports that the native folder chooser is unavailable here.
func pickFolder(context.Context) (string, error) {
	return "", fmt.Errorf("folder picker not supported on this platform")
}
