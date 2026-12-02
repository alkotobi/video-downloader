// Package testutil provides fakes shared by mdl's unit tests.
package testutil

import (
	"context"
	"os"
	"path/filepath"
)

// FakeExec records exec calls and returns a scripted error.
type FakeExec struct {
	Calls         [][]string
	Err           error
	CreateOutputs bool
}

// Run records name and args, then returns f.Err.
func (f *FakeExec) Run(_ context.Context, name string, args ...string) error {
	f.Calls = append(f.Calls, append([]string{name}, args...))
	if f.Err == nil && f.CreateOutputs && len(args) > 0 {
		destination := args[len(args)-1]
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(destination, []byte("merged"), 0o600); err != nil {
			return err
		}
	}
	return f.Err
}
