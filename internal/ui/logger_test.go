package ui_test

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"mdl/internal/ui"
)

func TestNewLoggerLevelFiltering(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	logger := ui.NewLogger(slog.LevelInfo, false, &buf)
	logger.Debug("hidden")
	logger.Info("visible")
	if strings.Contains(buf.String(), "hidden") {
		t.Fatalf("debug message leaked at info level: %q", buf.String())
	}
	if !strings.Contains(buf.String(), "visible") {
		t.Fatalf("info message missing: %q", buf.String())
	}
}

func TestNewLoggerDebugLevel(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	logger := ui.NewLogger(slog.LevelDebug, false, &buf)
	logger.Debug("detail")
	if !strings.Contains(buf.String(), "detail") {
		t.Fatalf("debug message missing: %q", buf.String())
	}
}
