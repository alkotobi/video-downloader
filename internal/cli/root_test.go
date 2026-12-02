package cli_test

import (
	"bytes"
	"testing"

	"mdl/internal/cli"
	"mdl/internal/core"
)

func TestVersionCommand(t *testing.T) {
	t.Parallel()
	var out, errOut bytes.Buffer
	opts := core.DefaultOptions()
	cmd := cli.NewRootCommand(&opts, &out, &errOut)
	cmd.SetArgs([]string{"version"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute(version) = %v", err)
	}
	if !bytes.Contains(out.Bytes(), []byte("mdl")) {
		t.Fatalf("version output = %q, want mdl", out.String())
	}
}

func TestGlobalFlagsBindToOptions(t *testing.T) {
	t.Parallel()
	opts := core.DefaultOptions()
	cmd := cli.NewRootCommand(&opts, &bytes.Buffer{}, &bytes.Buffer{})
	if err := cmd.ParseFlags([]string{"--verbose", "--quiet", "-f", "best[height<=720]"}); err != nil {
		t.Fatalf("ParseFlags = %v", err)
	}
	if !opts.Verbose || !opts.Quiet {
		t.Fatalf("Verbose=%v Quiet=%v, want true/true", opts.Verbose, opts.Quiet)
	}
	if opts.Format != "best[height<=720]" {
		t.Fatalf("Format = %q", opts.Format)
	}
}
