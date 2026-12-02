package mux

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"mdl/internal/testutil"
)

func TestMergeCopiesStreams(t *testing.T) {
	t.Parallel()
	fake := &testutil.FakeExec{}
	m := New("/usr/bin/ffmpeg", fake)
	if err := m.Merge(context.Background(), []string{"video.mp4", "audio.m4a"}, "out.mp4"); err != nil {
		t.Fatalf("Merge = %v", err)
	}
	want := []string{
		"/usr/bin/ffmpeg", "-y", "-i", "video.mp4", "-i", "audio.m4a",
		"-map", "0:v:0", "-map", "1:a:0", "-c", "copy", "-movflags", "+faststart", "out.mp4",
	}
	if !reflect.DeepEqual(fake.Calls, [][]string{want}) {
		t.Fatalf("calls = %v, want %v", fake.Calls, want)
	}
}

func TestRemux(t *testing.T) {
	t.Parallel()
	fake := &testutil.FakeExec{}
	m := New("ffmpeg", fake)
	if err := m.Remux(context.Background(), "input.ts", "output.mp4"); err != nil {
		t.Fatalf("Remux = %v", err)
	}
	want := []string{"ffmpeg", "-y", "-i", "input.ts", "-c", "copy", "-movflags", "+faststart", "output.mp4"}
	if !reflect.DeepEqual(fake.Calls, [][]string{want}) {
		t.Fatalf("calls = %v, want %v", fake.Calls, want)
	}
}

func TestExtractAudio(t *testing.T) {
	t.Parallel()
	fake := &testutil.FakeExec{}
	m := New("ffmpeg", fake)
	if err := m.ExtractAudio(context.Background(), "input.mp4", "out.mp3", "mp3", 5); err != nil {
		t.Fatalf("ExtractAudio = %v", err)
	}
	want := []string{"ffmpeg", "-y", "-i", "input.mp4", "-vn", "-c:a", "libmp3lame", "-q:a", "5", "out.mp3"}
	if !reflect.DeepEqual(fake.Calls, [][]string{want}) {
		t.Fatalf("calls = %v, want %v", fake.Calls, want)
	}
}

func TestExtractAudioRejectsUnknownFormat(t *testing.T) {
	t.Parallel()
	m := New("ffmpeg", &testutil.FakeExec{})
	err := m.ExtractAudio(context.Background(), "input.mp4", "out.xyz", "xyz", 5)
	if !errors.Is(err, ErrUnsupportedAudioFormat) {
		t.Fatalf("ExtractAudio = %v, want ErrUnsupportedAudioFormat", err)
	}
}

func TestMergePropagatesRunnerError(t *testing.T) {
	t.Parallel()
	want := errors.New("ffmpeg failed")
	m := New("ffmpeg", &testutil.FakeExec{Err: want})
	err := m.Merge(context.Background(), []string{"a", "b"}, "out.mp4")
	if !errors.Is(err, want) {
		t.Fatalf("Merge = %v, want %v", err, want)
	}
}
