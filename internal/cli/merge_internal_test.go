package cli

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"mdl/internal/core"
	"mdl/internal/extractor"
	"mdl/internal/httpx"
	"mdl/internal/mux"
	"mdl/internal/testutil"
)

func TestDownloadGroupMergesFormats(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", "1")
			w.Header().Set("Accept-Ranges", "bytes")
			return
		}
		fmt.Fprint(w, r.URL.Path[1:])
	}))
	defer server.Close()
	client, err := httpx.New(httpx.Config{MaxRetries: 0})
	if err != nil {
		t.Fatal(err)
	}
	deps := &extractor.Deps{HTTP: client}
	options := core.DefaultOptions()
	dir := t.TempDir()
	options.Output = filepath.Join(dir, "%(title)s.%(ext)s")
	info := &core.MediaInfo{ID: "id", Title: "clip"}
	group := []core.Format{
		{ID: "v", URL: server.URL + "/v", Protocol: core.ProtoHTTPS, Type: core.MediaVideoOnly, Ext: "mp4", VCodec: "avc1", ACodec: "none"},
		{ID: "a", URL: server.URL + "/a", Protocol: core.ProtoHTTPS, Type: core.MediaAudioOnly, Ext: "m4a", VCodec: "none", ACodec: "mp4a"},
	}
	fake := &testutil.FakeExec{CreateOutputs: true}
	post := mux.New("ffmpeg", fake)
	var out, errOut bytes.Buffer
	if err := downloadGroupWith(context.Background(), group, info, &options, deps, &out, &errOut, post); err != nil {
		t.Fatalf("downloadGroupWith = %v, stderr: %s", err, errOut.String())
	}
	dst := filepath.Join(dir, "clip.mp4")
	if _, err := os.Stat(dst); err != nil {
		t.Fatalf("merged output missing: %v", err)
	}
	want := []string{"ffmpeg", "-y", "-i", dst + ".v.part", "-i", dst + ".a.part", "-map", "0:v:0", "-map", "1:a:0", "-c", "copy", "-movflags", "+faststart", dst}
	if !reflect.DeepEqual(fake.Calls, [][]string{want}) {
		t.Fatalf("calls = %v, want %v", fake.Calls, want)
	}
}
