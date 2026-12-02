// Package ui renders logs and progress to the user on stderr.
package ui

import (
	"io"
	"log/slog"
)

// NewLogger returns a structured logger writing to w at the given level.
// Callers inject w so tests never touch the real stderr.
func NewLogger(level slog.Level, addSource bool, w io.Writer) *slog.Logger {
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{
		Level:     level,
		AddSource: addSource,
	}))
}

// ParseLevel maps the CLI verbosity flags to an slog level.
func ParseLevel(verbose, quiet bool) slog.Level {
	switch {
	case quiet:
		return slog.LevelError
	case verbose:
		return slog.LevelDebug
	default:
		return slog.LevelInfo
	}
}
