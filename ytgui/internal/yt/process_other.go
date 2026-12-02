//go:build !unix

package yt

import "os/exec"

// configureProcessGroup is a platform no-op on non-unix targets: Go's
// context-based cancellation of exec.Command already kills the direct child.
func configureProcessGroup(cmd *exec.Cmd) {}

// killGroup is a non-unix no-op.
func killGroup(cmd *exec.Cmd) {}
