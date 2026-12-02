package config

import (
	"path/filepath"
	"testing"
)

func TestParseDefaults(t *testing.T) {
	c, err := Parse(nil)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if c.Format != "bestvideo+bestaudio/best" {
		t.Errorf("format = %q", c.Format)
	}
	if c.SearchLimit != 30 {
		t.Errorf("search limit = %d, want 30", c.SearchLimit)
	}
	if c.OutDir == "" {
		t.Error("out dir default not set")
	}
	if !filepath.IsAbs(c.DataDir) {
		t.Errorf("data dir %q should be absolute", c.DataDir)
	}
	// Downloader target and template are derived and non-empty.
	if outDir, tmpl := c.Downloader(); outDir == "" || tmpl == "" {
		t.Errorf("Downloader = %q,%q", outDir, tmpl)
	}
}

func TestParseFlagOverridesEnvInt(t *testing.T) {
	t.Setenv("YTGUI_SEARCH_LIMIT", "5")
	c, err := Parse([]string{"--search-limit", "7"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if c.SearchLimit != 7 {
		t.Errorf("search limit = %d, want 7 (flag overrides env)", c.SearchLimit)
	}
}

func TestParseFlagOverridesEnv(t *testing.T) {
	t.Setenv("YTGUI_FORMAT", "from-env")
	c, err := Parse([]string{"--format", "flag-wins"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if c.Format != "flag-wins" {
		t.Errorf("format = %q, want flag-wins (flag overrides env)", c.Format)
	}
}

func TestParseVerbose(t *testing.T) {
	t.Setenv("YTGUI_VERBOSE", "1")
	c, err := Parse(nil)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !c.Verbose {
		t.Error("YTGUI_VERBOSE=1 should enable verbose")
	}

	c, err = Parse([]string{"--verbose=false"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if c.Verbose {
		t.Error("--verbose=false should disable verbose even when env is set")
	}
}

func TestNormalizeGuards(t *testing.T) {
	c := &Config{SearchLimit: 0, Width: 0, Height: 0, Title: ""}
	if err := c.normalize(); err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if c.SearchLimit != 30 {
		t.Errorf("search limit = %d, want 30", c.SearchLimit)
	}
	if c.Width != 480 || c.Height != 360 {
		t.Errorf("dimensions = %d,%d, want 480,360", c.Width, c.Height)
	}
	if c.Title == "" {
		t.Error("title default not set")
	}
}

func TestParseHelp(t *testing.T) {
	_, err := Parse([]string{"-h"})
	if err == nil {
		t.Error("expected usage error for -h")
	}
}
