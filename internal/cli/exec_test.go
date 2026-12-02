package cli

import (
	"context"
	"strings"
	"testing"
)

func TestDefaultExecRunnerNoShellSubstitutesPath(t *testing.T) {
	t.Parallel()
	var name string
	var args []string
	fn := func(_ context.Context, n string, a ...string) ([]byte, error) {
		name, args = n, a
		return nil, nil
	}
	err := func() error {
		r := defaultExecRunner{exec: fn}
		return r.Run(context.Background(), false, "ffmpeg -i {} -f null -", "/tmp/clip.mp4")
	}()
	if err != nil {
		t.Fatalf("Run = %v", err)
	}
	if name != "ffmpeg" {
		t.Fatalf("name = %q, want ffmpeg", name)
	}
	want := []string{"-i", "/tmp/clip.mp4", "-f", "null", "-"}
	if len(args) != len(want) {
		t.Fatalf("args = %v, want %v", args, want)
	}
	for i := range want {
		if args[i] != want[i] {
			t.Fatalf("args[%d] = %q, want %q", i, args[i], want[i])
		}
	}
}

func TestDefaultExecRunnerShellWraps(t *testing.T) {
	t.Parallel()
	var args []string
	fn := func(_ context.Context, _ string, a ...string) ([]byte, error) {
		args = a
		return nil, nil
	}
	r := defaultExecRunner{exec: fn}
	if err := r.Run(context.Background(), true, "echo {}", "/tmp/ok.mp4"); err != nil {
		t.Fatalf("Run = %v", err)
	}
	shell, shellFlag := shellForOS()
	if len(args) < 2 || args[0] != shellFlag || args[len(args)-1] != "echo /tmp/ok.mp4" {
		t.Fatalf("args = %v, want flag %q and last echo /tmp/ok.mp4", args, shellFlag)
	}
	_ = shell
}

func TestDefaultExecRunnerEmptyNoShellIsNoop(t *testing.T) {
	t.Parallel()
	called := false
	r := defaultExecRunner{exec: func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		called = true
		return nil, nil
	}}
	if err := r.Run(context.Background(), false, "", "/tmp/x"); err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}
	if called {
		t.Fatalf("exec should not be called for empty command")
	}
}

func TestDefaultExecRunnerWrapsError(t *testing.T) {
	t.Parallel()
	r := defaultExecRunner{exec: func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte("boom"), context.Canceled
	}}
	err := r.Run(context.Background(), false, "fake", "/tmp/x")
	if err == nil {
		t.Fatalf("Run = nil, want error")
	}
	if got := err.Error(); !strings.Contains(got, "boom") {
		t.Fatalf("error = %q, want to contain boom", got)
	}
}
