// White-box test for CLI configuration resolution.
package cli

import (
	"os"
	"path/filepath"
	"testing"

	"mdl/internal/core"
)

func envLookupFrom(env map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		v, ok := env[name]
		return v, ok
	}
}

func TestConfigResolutionPrecedence(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "mdl.toml")
	// config sets retries=4 and output.
	if err := os.WriteFile(cfg, []byte("retries=4\noutput=\"%(title)s.%(ext)s\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// env overrides retries to 7.
	lookup := envLookupFrom(map[string]string{"MDL_RETRIES": "7"})
	probe := &core.Options{}
	probe.ConfigFile = cfg
	got := resolveConfig(probe, discardWriter{}, lookup)
	if got.Retries != 7 {
		t.Fatalf("retries = %d, want 7 (env wins over config)", got.Retries)
	}
	if got.Output != "%(title)s.%(ext)s" {
		t.Fatalf("output = %q, want config value", got.Output)
	}
}

func TestConfigResolutionNoConfig(t *testing.T) {
	probe := &core.Options{}
	probe.NoConfig = true
	got := resolveConfig(probe, discardWriter{}, envLookupFrom(map[string]string{"MDL_RETRIES": "9"}))
	if got != probe {
		t.Fatal("NoConfig must return the probe unchanged")
	}
}

func TestPreParseConfigFlags(t *testing.T) {
	got := preParseConfig([]string{"--config", "x.toml", "--no-config"})
	if got.ConfigFile != "x.toml" {
		t.Fatalf("ConfigFile = %q, want x.toml", got.ConfigFile)
	}
	if !got.NoConfig {
		t.Fatal("NoConfig = false, want true")
	}
}

// discardWriter discards error output.
type discardWriter struct{}

func (discardWriter) Write(p []byte) (int, error) { return len(p), nil }
