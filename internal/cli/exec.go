// Package cli: post-download command execution.
//
// This file runs the command from --exec after each downloaded media file,
// substituting the output path for the "{}" placeholder. By default the
// command is split into argv and run without a shell; --exec-shell runs it
// through a shell.
package cli

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// execRunner runs a post-download command, substituting path for "{}".
type execRunner interface {
	Run(ctx context.Context, useShell bool, command, path string) error
}

// defaultExecRunner execs commands with argv arrays (no shell) by default.
type defaultExecRunner struct {
	// exec runs a command, capturing combined output. It defaults to the
	// real system exec and may be replaced in tests.
	exec func(ctx context.Context, name string, args ...string) ([]byte, error)
}

// Run executes command, replacing "{}" with path. When useShell is false the
// command is split into argv and run directly; when true it is passed to the
// system shell. It returns a wrapped error carrying stderr when the command
// fails.
func (r defaultExecRunner) Run(ctx context.Context, useShell bool, command, path string) error {
	runner := r.exec
	if runner == nil {
		runner = realExec
	}
	if !useShell {
		fields := strings.Fields(command)
		for i, f := range fields {
			fields[i] = strings.ReplaceAll(f, "{}", path)
		}
		if len(fields) == 0 {
			return nil
		}
		out, err := runner(ctx, fields[0], fields[1:]...)
		if err != nil {
			return fmt.Errorf("run --exec command: %w: %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	shell, shellFlag := shellForOS()
	full := strings.ReplaceAll(command, "{}", path)
	out, err := runner(ctx, shell, shellFlag, full)
	if err != nil {
		return fmt.Errorf("run --exec command: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// shellForOS returns the shell binary and flag to use for --exec-shell.
func shellForOS() (string, string) {
	if runtime.GOOS == "windows" {
		return "cmd", "/C"
	}
	return "sh", "-c"
}

// realExec execs a binary with argv and returns its combined output.
func realExec(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return out, err
}
