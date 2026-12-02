package core_test

import (
	"strings"
	"testing"

	"mdl/internal/core"
)

func validInfo() *core.MediaInfo {
	return &core.MediaInfo{
		ID:        "abc123",
		Title:     "A title",
		Extractor: "direct",
		Formats: []core.Format{
			{ID: "hd", URL: "https://example.com/v.mp4", Type: core.MediaVideoAudio, Ext: "mp4", VCodec: "avc1", ACodec: "mp4a"},
		},
	}
}

func TestMediaInfoValidateValid(t *testing.T) {
	t.Parallel()
	if err := validInfo().Validate(); err != nil {
		t.Fatalf("Validate(valid) = %v, want nil", err)
	}
}

func TestMediaInfoValidateFillsTitleFromID(t *testing.T) {
	t.Parallel()
	info := validInfo()
	info.Title = ""
	if err := info.Validate(); err != nil {
		t.Fatalf("Validate(empty title) = %v, want nil", err)
	}
	if info.Title != info.ID {
		t.Fatalf("Title = %q, want %q", info.Title, info.ID)
	}
}

func TestMediaInfoValidateRejectsEmptyID(t *testing.T) {
	t.Parallel()
	info := validInfo()
	info.ID = ""
	if err := info.Validate(); err == nil {
		t.Fatal("Validate(empty ID) = nil, want error")
	}
}

func TestMediaInfoValidateRejectsNoFormats(t *testing.T) {
	t.Parallel()
	info := validInfo()
	info.Formats = nil
	if err := info.Validate(); err == nil {
		t.Fatal("Validate(no formats) = nil, want error")
	}
}

func TestMediaInfoValidateRejectsDuplicateFormatID(t *testing.T) {
	t.Parallel()
	info := validInfo()
	info.Formats = append(info.Formats, info.Formats[0])
	if err := info.Validate(); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("Validate(duplicate ID) = %v, want duplicate error", err)
	}
}

func TestMediaInfoValidateRejectsRelativeFormatURL(t *testing.T) {
	t.Parallel()
	info := validInfo()
	info.Formats[0].URL = "/relative.mp4"
	if err := info.Validate(); err == nil || !strings.Contains(err.Error(), "absolute") {
		t.Fatalf("Validate(relative URL) = %v, want absolute URL error", err)
	}
}

func TestMediaInfoValidateRejectsBadUploadDate(t *testing.T) {
	t.Parallel()
	info := validInfo()
	info.UploadDate = "2024-01-01"
	if err := info.Validate(); err == nil || !strings.Contains(err.Error(), "upload_date") {
		t.Fatalf("Validate(bad date) = %v, want upload_date error", err)
	}
}

func TestMediaInfoValidateRejectsInconsistentCodecs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		mutate func(*core.Format)
	}{
		{"video with audio codec", func(f *core.Format) { f.Type = core.MediaVideoOnly; f.ACodec = "mp4a" }},
		{"audio with video codec", func(f *core.Format) { f.Type = core.MediaAudioOnly; f.VCodec = "avc1" }},
		{"muxed without audio", func(f *core.Format) { f.ACodec = "none" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			info := validInfo()
			tc.mutate(&info.Formats[0])
			if err := info.Validate(); err == nil {
				t.Fatalf("Validate(%s) = nil, want error", tc.name)
			}
		})
	}
}

func TestMediaInfoValidateAllowsEmptyCodecs(t *testing.T) {
	t.Parallel()
	info := validInfo()
	info.Formats[0].VCodec = ""
	info.Formats[0].ACodec = ""
	if err := info.Validate(); err != nil {
		t.Fatalf("Validate(unknown codecs) = %v, want nil", err)
	}
}
