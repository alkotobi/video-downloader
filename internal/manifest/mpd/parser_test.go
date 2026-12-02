package mpd

import (
	"errors"
	"testing"

	"mdl/internal/core"
)

const sampleMPD = `<?xml version="1.0"?>
<MPD xmlns="urn:mpeg:dash:schema:mpd:2011" type="static" mediaPresentationDuration="PT1M" profiles="urn:mpeg:dash:profile:isoff-live:2011">
  <BaseURL>cdn/</BaseURL>
  <Period>
    <AdaptationSet mimeType="video/mp4" contentType="video" codecs="avc1.4d401f">
      <SegmentTemplate media="v/$Number$.m4s" initialization="v/init.m4s" duration="4" startNumber="1"/>
      <Representation id="v1" bandwidth="2500000" width="1280" height="720" frameRate="30"/>
    </AdaptationSet>
    <AdaptationSet mimeType="audio/mp4" contentType="audio" codecs="mp4a.40.2">
      <SegmentTemplate timescale="48000" media="a/$Number$.m4s" initialization="a/init.m4s">
        <SegmentTimeline><S t="0" d="96000" r="2"/></SegmentTimeline>
      </SegmentTemplate>
      <Representation id="a1" bandwidth="128000" audioSamplingRate="48000"/>
    </AdaptationSet>
  </Period>
</MPD>`

func TestParse(t *testing.T) {
	t.Parallel()
	m, err := Parse([]byte(sampleMPD), "https://example.com/dash/manifest.mpd")
	if err != nil {
		t.Fatalf("Parse = %v", err)
	}
	if len(m.Representations) != 2 {
		t.Fatalf("len(Representations) = %d", len(m.Representations))
	}
	video := m.Representations[0]
	if video.ID != "v1" || video.Height != 720 || video.Bandwidth != 2500000 {
		t.Fatalf("video = %+v", video)
	}
	if len(video.Segments) != 16 {
		t.Fatalf("len(video.Segments) = %d, want 16 (init + 15)", len(video.Segments))
	}
	if video.Segments[0].URL != "https://example.com/dash/cdn/v/init.m4s" {
		t.Fatalf("init URL = %q", video.Segments[0].URL)
	}
	audio := m.Representations[1]
	if len(audio.Segments) != 4 {
		t.Fatalf("len(audio.Segments) = %d, want 4", len(audio.Segments))
	}
	formats := Formats(m)
	if len(formats) != 2 || formats[0].Type != core.MediaVideoOnly || formats[1].Type != core.MediaAudioOnly {
		t.Fatalf("Formats = %+v", formats)
	}
	if formats[0].TBitrate != 2500 {
		t.Fatalf("TBitrate = %d", formats[0].TBitrate)
	}
}

func TestParseDRM(t *testing.T) {
	t.Parallel()
	source := `<MPD xmlns="urn:mpeg:dash:schema:mpd:2011"><Period><AdaptationSet><ContentProtection schemeIdUri="urn:uuid:edef8ba9-79d6-4ace-a3c8-27dcd51d21ed"/><Representation id="v1" bandwidth="1"><BaseURL>v.mp4</BaseURL></Representation></AdaptationSet></Period></MPD>`
	_, err := Parse([]byte(source), "https://example.com/m.mpd")
	if !errors.Is(err, core.ErrDRM) {
		t.Fatalf("Parse(DRM) = %v, want ErrDRM", err)
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte(sampleMPD))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = Parse(data, "https://example.com/m.mpd")
	})
}
