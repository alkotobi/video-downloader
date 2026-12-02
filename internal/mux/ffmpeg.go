// Package mux wraps ffmpeg for remuxing, merging, and audio extraction.
package mux

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// ErrUnsupportedAudioFormat is returned when ExtractAudio cannot encode to the requested format.
var ErrUnsupportedAudioFormat = errors.New("unsupported audio format")

// Runner executes an external binary with argv and no shell.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) error
}

// ExecRunner runs binaries with exec.CommandContext.
type ExecRunner struct{}

// Run executes name with args and returns an error carrying stderr when it fails.
func (ExecRunner) Run(ctx context.Context, name string, args ...string) error {
	command := exec.CommandContext(ctx, name, args...)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("run %s: %w: %s", name, err, strings.TrimSpace(string(output)))
	}
	return nil
}

// Muxer performs ffmpeg-based post-processing.
type Muxer struct {
	ffmpeg string
	runner Runner
}

// New returns a Muxer that invokes ffmpeg through runner.
func New(ffmpeg string, runner Runner) *Muxer {
	if ffmpeg == "" {
		ffmpeg = "ffmpeg"
	}
	if runner == nil {
		runner = ExecRunner{}
	}
	return &Muxer{ffmpeg: ffmpeg, runner: runner}
}

// Merge combines one video and one audio input into dst with stream copy.
func (m *Muxer) Merge(ctx context.Context, inputs []string, dst string) error {
	if len(inputs) != 2 {
		return fmt.Errorf("merge requires exactly 2 inputs, got %d", len(inputs))
	}
	args := []string{
		"-y", "-i", inputs[0], "-i", inputs[1],
		"-map", "0:v:0", "-map", "1:a:0", "-c", "copy", "-movflags", "+faststart", dst,
	}
	return m.run(ctx, args)
}

// Remux copies streams from input into dst without re-encoding.
func (m *Muxer) Remux(ctx context.Context, input, dst string) error {
	return m.run(ctx, []string{"-y", "-i", input, "-c", "copy", "-movflags", "+faststart", dst})
}

// ExtractAudio encodes the audio stream of input into dst at the given quality.
func (m *Muxer) ExtractAudio(ctx context.Context, input, dst, format string, quality int) error {
	codec, err := audioCodec(format)
	if err != nil {
		return err
	}
	args := []string{"-y", "-i", input, "-vn", "-c:a", codec}
	if strings.HasPrefix(codec, "libmp3lame") || strings.HasPrefix(codec, "libopus") {
		args = append(args, "-q:a", fmt.Sprintf("%d", quality))
	}
	args = append(args, dst)
	return m.run(ctx, args)
}

func (m *Muxer) run(ctx context.Context, args []string) error {
	if err := m.runner.Run(ctx, m.ffmpeg, args...); err != nil {
		return fmt.Errorf("ffmpeg: %w", err)
	}
	return nil
}

func audioCodec(format string) (string, error) {
	switch strings.ToLower(strings.TrimPrefix(format, ".")) {
	case "mp3":
		return "libmp3lame", nil
	case "m4a", "aac":
		return "aac", nil
	case "opus":
		return "libopus", nil
	case "flac":
		return "flac", nil
	case "wav":
		return "pcm_s16le", nil
	default:
		return "", fmt.Errorf("%w: %q", ErrUnsupportedAudioFormat, format)
	}
}

// PostProcessor is the post-download seam used by the CLI for muxing.
type PostProcessor interface {
	Merge(ctx context.Context, inputs []string, dst string) error
	Remux(ctx context.Context, input, dst string) error
	ExtractAudio(ctx context.Context, input, dst, format string, quality int) error
}

var _ PostProcessor = (*Muxer)(nil)
