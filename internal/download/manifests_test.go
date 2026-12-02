package download

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"mdl/internal/core"
)

func TestHLSDownloaderResolvesPlaylist(t *testing.T) {
	t.Parallel()
	playlist := "#EXTM3U\n#EXT-X-TARGETDURATION:2\n#EXTINF:1,\na\n#EXTINF:1,\nb\n#EXT-X-ENDLIST\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/index.m3u8" {
			fmt.Fprint(w, playlist)
			return
		}
		fmt.Fprint(w, r.URL.Path[1:])
	}))
	defer server.Close()
	format := &core.Format{ID: "hls", URL: server.URL + "/index.m3u8", Protocol: core.ProtoHLS}
	dst := filepath.Join(t.TempDir(), "out.mp4")
	if _, err := For(core.ProtoHLS, segmentClient(t)).Download(context.Background(), format, dst, NopSink{}); err != nil {
		t.Fatalf("Download = %v", err)
	}
	data, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "ab" {
		t.Fatalf("output = %q, want ab", data)
	}
}

func TestDASHDownloaderResolvesManifest(t *testing.T) {
	t.Parallel()
	manifest := `<MPD xmlns="urn:mpeg:dash:schema:mpd:2011" mediaPresentationDuration="PT2S"><Period><AdaptationSet mimeType="video/mp4"><SegmentTemplate media="$Number$.m4s" duration="1"/><Representation id="v1" bandwidth="100"/></AdaptationSet></Period></MPD>`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/manifest.mpd" {
			fmt.Fprint(w, manifest)
			return
		}
		fmt.Fprint(w, r.URL.Path[1:])
	}))
	defer server.Close()
	format := &core.Format{ID: "v1", URL: server.URL + "/manifest.mpd", Protocol: core.ProtoDASH}
	dst := filepath.Join(t.TempDir(), "out.mp4")
	if _, err := For(core.ProtoDASH, segmentClient(t)).Download(context.Background(), format, dst, NopSink{}); err != nil {
		t.Fatalf("Download = %v", err)
	}
	data, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "1.m4s2.m4s" {
		t.Fatalf("output = %q, want 1.m4s2.m4s", data)
	}
}
