package m3u8

import (
	"strings"
	"testing"

	"mdl/internal/core"
)

const master = `#EXTM3U
#EXT-X-VERSION:6
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="audio",NAME="English",LANGUAGE="en",DEFAULT=YES,URI="audio.m3u8"
#EXT-X-STREAM-INF:BANDWIDTH=2500000,AVERAGE-BANDWIDTH=2300000,RESOLUTION=1280x720,CODECS="avc1.4d401f,mp4a.40.2",AUDIO="audio"
video/720.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=800000,RESOLUTION=640x360,CODECS="avc1.42e01e,mp4a.40.2"
video/360.m3u8
`

const media = `#EXTM3U
#EXT-X-VERSION:4
#EXT-X-TARGETDURATION:10
#EXT-X-MEDIA-SEQUENCE:7
#EXT-X-KEY:METHOD=AES-128,URI="key.bin",IV=0x00000000000000000000000000000007
#EXT-X-MAP:URI="init.mp4"
#EXTINF:10.0,
seg7.ts
#EXTINF:9.5,
seg8.ts
#EXT-X-ENDLIST
`

func TestParseMaster(t *testing.T) {
	t.Parallel()
	pl, err := Parse([]byte(master), "https://example.com/master.m3u8")
	if err != nil {
		t.Fatalf("Parse = %v", err)
	}
	if len(pl.Variants) != 2 {
		t.Fatalf("len(Variants) = %d", len(pl.Variants))
	}
	if pl.Variants[0].Height != 720 || pl.Variants[0].Bandwidth != 2500000 {
		t.Fatalf("variant = %+v", pl.Variants[0])
	}
	if pl.Variants[0].URI != "https://example.com/video/720.m3u8" {
		t.Fatalf("variant URI = %q", pl.Variants[0].URI)
	}
	formats := Formats(pl)
	if len(formats) != 3 || formats[0].TBitrate != 2500 || formats[0].Type != core.MediaVideoOnly {
		t.Fatalf("Formats = %+v", formats)
	}
	if formats[2].Type != core.MediaAudioOnly || formats[2].Language != "en" {
		t.Fatalf("audio format = %+v", formats[2])
	}
}

func TestParseMedia(t *testing.T) {
	t.Parallel()
	pl, err := Parse([]byte(media), "https://example.com/v/playlist.m3u8")
	if err != nil {
		t.Fatalf("Parse = %v", err)
	}
	if pl.IsLive || len(pl.Segments) != 3 {
		t.Fatalf("IsLive=%v segments=%d", pl.IsLive, len(pl.Segments))
	}
	if !pl.Segments[0].Init || pl.Segments[0].URL != "https://example.com/v/init.mp4" {
		t.Fatalf("init segment = %+v", pl.Segments[0])
	}
	if pl.Segments[1].URL != "https://example.com/v/seg7.ts" {
		t.Fatalf("segment URL = %q", pl.Segments[1].URL)
	}
	if pl.Encryption == nil || pl.Encryption.Method != "AES-128" || len(pl.Encryption.IV) != 16 {
		t.Fatalf("Encryption = %+v", pl.Encryption)
	}
	if pl.Map == nil || pl.Map.URI != "https://example.com/v/init.mp4" {
		t.Fatalf("Map = %+v", pl.Map)
	}
}

func TestParseRelativeWithQuery(t *testing.T) {
	t.Parallel()
	source := "#EXTM3U\n#EXTINF:1,\nseg.ts?token=x\n#EXT-X-ENDLIST\n"
	pl, err := Parse([]byte(source), "https://example.com/a/b/index.m3u8?sig=1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pl.Segments[0].URL, "/a/b/seg.ts?token=x") {
		t.Fatalf("segment = %q", pl.Segments[0].URL)
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte(master))
	f.Add([]byte(media))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = Parse(data, "https://example.com/index.m3u8")
	})
}
