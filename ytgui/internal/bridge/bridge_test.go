package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ytgui/internal/config"
	"ytgui/internal/history"
	"ytgui/internal/yt"
)

// recordedSink captures events emitted toward the webview, in order.
type recordedSink struct{ events []recorded }

type recorded struct {
	event string
	body  []byte
}

func (r *recordedSink) Sink(event string, body []byte) {
	r.events = append(r.events, recorded{event, append([]byte(nil), body...)})
}

func rpc(t *testing.T, method string, params any) []byte {
	t.Helper()
	p, _ := json.Marshal(params)
	env, _ := json.Marshal(RPCRequest{ID: json.Number("7"), Method: method, Params: p})
	return env
}

func dispatch(t *testing.T, b *Bridge, sink *recordedSink, method string, params any) RPCResponse {
	t.Helper()
	before := len(sink.events)
	b.HandleIPC(ipcRPC, rpc(t, method, params))
	if len(sink.events) != before+1 {
		t.Fatalf("%s: expected 1 response, got %d", method, len(sink.events)-before)
	}
	var resp RPCResponse
	if err := json.Unmarshal(sink.events[len(sink.events)-1].body, &resp); err != nil {
		t.Fatalf("%s: unmarshal response: %v", method, err)
	}
	return resp
}

func TestEmitterBufferUntilReady(t *testing.T) {
	var sink recordedSink
	e := NewEmitter(sink.Sink)
	e.Emit(EventBus, []byte(`{"type":"x","properties":{}}`))
	if len(sink.events) != 0 {
		t.Fatalf("emitted before ready: %d", len(sink.events))
	}
	e.MarkReady()
	e.Emit(EventBus, []byte(`{"type":"y","properties":{}}`))
	if len(sink.events) != 2 {
		t.Fatalf("expected 2 events after ready, got %d", len(sink.events))
	}
	if sink.events[0].event != EventBus {
		t.Errorf("event name = %q", sink.events[0].event)
	}
}

func TestDispatchUnknownMethod(t *testing.T) {
	var sink recordedSink
	b := New(config.Config{DataDir: t.TempDir(), Format: "best"}, sink.Sink)
	b.emitter.MarkReady()
	b.HandleIPC(ipcRPC, rpc(t, "does.not.exist", map[string]any{}))
	if len(sink.events) != 1 {
		t.Fatalf("expected 1 response, got %d", len(sink.events))
	}
	var resp RPCResponse
	if err := json.Unmarshal(sink.events[0].body, &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.OK {
		t.Error("expected error response for unknown method")
	}
	if resp.ID.String() != "7" {
		t.Errorf("response id = %q, want 7", resp.ID)
	}
}

func TestHandleInfo(t *testing.T) {
	var sink recordedSink
	b := New(config.Config{DataDir: t.TempDir(), Format: "best"}, sink.Sink)
	b.emitter.MarkReady()
	b.HandleIPC(ipcRPC, rpc(t, MethodAppInfo, map[string]any{}))
	if len(sink.events) != 1 {
		t.Fatalf("expected 1 response, got %d", len(sink.events))
	}
	var resp RPCResponse
	_ = json.Unmarshal(sink.events[0].body, &resp)
	if !resp.OK {
		t.Fatalf("app.info failed: %v", resp.Error)
	}
	var info AppInfo
	_ = json.Unmarshal(resp.Result, &info)
	if info.Format != "best" {
		t.Errorf("info.format = %q, want best", info.Format)
	}
}

// TestSearchWithFakeYtDlp drives a real search through a tiny fake yt-dlp
// script written to a temp dir — no network required.
func TestSearchWithFakeYtDlp(t *testing.T) {
	tmp := t.TempDir()
	script := `#!/bin/sh
# Fake yt-dlp: emit a fixed flat playlist in yt-dlp's native -J shape.
echo '{"_type":"playlist","title":"r","entries":[{"id":"1","title":"One","url":"http://x/1","channel":"C"},{"id":"2","title":"Two","url":"http://x/2","channel":"C"}]}'
exit 0
`
	path := filepath.Join(tmp, "yt-dlp")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	var sink recordedSink
	b := New(config.Config{Bin: path, DataDir: tmp}, sink.Sink)
	b.emitter.MarkReady()

	b.HandleIPC(ipcRPC, rpc(t, MethodYtSearch, SearchParams{Query: "hi", N: 2}))
	if len(sink.events) != 1 {
		t.Fatalf("expected 1 response, got %d", len(sink.events))
	}
	var resp RPCResponse
	_ = json.Unmarshal(sink.events[0].body, &resp)
	if !resp.OK {
		t.Fatalf("search failed: %v", resp.Error)
	}
	var out yt.Browse
	if err := json.Unmarshal(resp.Result, &out); err != nil {
		t.Fatalf("unmarshal browse: %v", err)
	}
	if len(out.Items) != 2 || out.Items[0].ID != "1" {
		t.Errorf("unexpected items: %+v", out.Items)
	}
}

// TestHandleIPCNativeViewWire reproduces the real webview transport: nativeView
// wraps the RPC payload in {"e":..,"s":0,"d":{..}}. The bridge must unwrap "d"
// or every UI button appears dead.
func TestHandleIPCNativeViewWire(t *testing.T) {
	var sink recordedSink
	b := New(config.Config{DataDir: t.TempDir()}, sink.Sink)
	b.emitter.MarkReady()

	inner := rpc(t, MethodYtSearch, SearchParams{})
	wire := append([]byte(`{"e":"rpc","s":0,"d":`), inner...)
	wire = append(wire, '}')

	b.HandleIPC(ipcRPC, wire)
	if len(sink.events) != 1 {
		t.Fatalf("expected 1 response, got %d", len(sink.events))
	}
	var resp RPCResponse
	_ = json.Unmarshal(sink.events[0].body, &resp)
	if resp.ID.String() != "7" {
		t.Errorf("response id = %q, want 7 (wire payload was not unwrapped)", resp.ID)
	}
	if resp.OK || !strings.Contains(resp.Error, "empty query") {
		t.Errorf("response = ok:%t err:%q, want empty query error", resp.OK, resp.Error)
	}
}

func TestRPCPayloadFallsBackToPlainRequest(t *testing.T) {
	plain := rpc(t, MethodAppInfo, map[string]any{})
	if got := rpcPayload(plain); !bytes.Equal(got, plain) {
		t.Errorf("rpcPayload(plain) = %s, want %s", got, plain)
	}
}

// TestVerboseLogsRequests makes sure the debug trail contains the method name
// so a stuck button can be diagnosed from the terminal.
func TestVerboseLogsRequests(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(prev)

	var sink recordedSink
	b := New(config.Config{DataDir: t.TempDir(), Verbose: true, Format: "best"}, sink.Sink)
	b.emitter.MarkReady()
	b.HandleIPC(ipcRPC, rpc(t, MethodAppInfo, map[string]any{}))

	out := buf.String()
	for _, want := range []string{"bridge: ipc event=rpc", "bridge: rpc method=app.info", "bridge: dispatch app.info"} {
		if !strings.Contains(out, want) {
			t.Errorf("verbose log missing %q\n%s", want, out)
		}
	}
}

func TestHandleUpdateWithLocalBinary(t *testing.T) {
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "yt-dlp"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	var sink recordedSink
	b := New(config.Config{DataDir: tmp}, sink.Sink)
	b.emitter.MarkReady()
	b.HandleIPC(ipcRPC, rpc(t, MethodYtUpdate, map[string]any{}))

	if len(sink.events) != 1 {
		t.Fatalf("expected 1 response, got %d", len(sink.events))
	}
	var resp RPCResponse
	_ = json.Unmarshal(sink.events[0].body, &resp)
	if !resp.OK {
		t.Fatalf("yt.update failed: %v", resp.Error)
	}
	var out struct {
		OK       bool `json:"ok"`
		HasLocal bool `json:"hasLocal"`
	}
	_ = json.Unmarshal(resp.Result, &out)
	if !out.OK || !out.HasLocal {
		t.Errorf("update result = %+v, want ok + hasLocal", out)
	}
}

// TestDownloadWithFakeYtDlp drives the download button's handler through a fake
// yt-dlp that prints one progress line and the done marker.
func TestDownloadWithFakeYtDlp(t *testing.T) {
	tmp := t.TempDir()
	script := `#!/bin/sh
echo '[download]  50.0% of  10.00MiB at  2.30MiB/s ETA 00:03'
echo 'YTGUI_DONE: /tmp/out.mp4'
exit 0
`
	path := filepath.Join(tmp, "yt-dlp")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	events := make(chan recorded, 64)
	sink := func(event string, payload []byte) {
		events <- recorded{event, append([]byte(nil), payload...)}
	}
	b := New(config.Config{Bin: path, DataDir: tmp}, sink)
	b.emitter.MarkReady()
	b.HandleIPC(ipcRPC, rpc(t, MethodYtDownload, DownloadParams{URL: "https://example.test/v", Format: "best"}))

	timeout := time.After(5 * time.Second)
	sawProgress := false
	var done DownloadResult
	for done.JobID == "" {
		select {
		case ev := <-events:
			if ev.event == EventRPCResponse {
				var resp RPCResponse
				_ = json.Unmarshal(ev.body, &resp)
				if !resp.OK {
					t.Fatalf("download start failed: %s", resp.Error)
				}
				continue
			}
			if ev.event != EventBus {
				continue
			}
			var env BusEnvelope
			if err := json.Unmarshal(ev.body, &env); err != nil {
				t.Fatalf("bus envelope: %v", err)
			}
			switch env.Type {
			case EventTypeProgress:
				var p yt.Progress
				_ = json.Unmarshal(env.Properties, &p)
				if p.Percent == 50 {
					sawProgress = true
				}
			case EventTypeDone:
				if err := json.Unmarshal(env.Properties, &done); err != nil {
					t.Fatalf("download.done: %v", err)
				}
			}
		case <-timeout:
			t.Fatalf("timed out waiting for download.done; progress seen=%t", sawProgress)
		}
	}

	if !sawProgress {
		t.Error("expected a 50% progress event")
	}
	if done.Status != "done" || done.File != "/tmp/out.mp4" {
		t.Errorf("download.done = %+v, want status done file /tmp/out.mp4", done)
	}
	b.mu.Lock()
	pending := len(b.jobs)
	b.mu.Unlock()
	if pending != 0 {
		t.Errorf("jobs map still has %d entry after completion", pending)
	}
}

func TestHandlePickFolderUpdatesDefaultDir(t *testing.T) {
	var sink recordedSink
	b := New(config.Config{DataDir: t.TempDir()}, sink.Sink)
	b.AppWindow = &AppWindow{PickFolder: func(context.Context) (string, error) {
		return "/Users/me/Movies", nil
	}}
	b.emitter.MarkReady()

	b.HandleIPC(ipcRPC, rpc(t, MethodAppPickFolder, map[string]any{}))
	if len(sink.events) != 1 {
		t.Fatalf("expected 1 response, got %d", len(sink.events))
	}
	var resp RPCResponse
	_ = json.Unmarshal(sink.events[0].body, &resp)
	if !resp.OK {
		t.Fatalf("app.pickFolder failed: %v", resp.Error)
	}
	var out struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(resp.Result, &out)
	if out.Path != "/Users/me/Movies" {
		t.Errorf("path = %q", out.Path)
	}
	if b.outDir != "/Users/me/Movies" || b.info.OutDir != "/Users/me/Movies" {
		t.Errorf("default outDir = %q, info = %q", b.outDir, b.info.OutDir)
	}
}

func TestHandlePickFolderCancelKeepsDefaultDir(t *testing.T) {
	var sink recordedSink
	b := New(config.Config{DataDir: t.TempDir(), OutDir: "/old"}, sink.Sink)
	b.AppWindow = &AppWindow{PickFolder: func(context.Context) (string, error) {
		return "", nil
	}}
	b.emitter.MarkReady()

	b.HandleIPC(ipcRPC, rpc(t, MethodAppPickFolder, map[string]any{}))
	var resp RPCResponse
	_ = json.Unmarshal(sink.events[0].body, &resp)
	if !resp.OK {
		t.Fatalf("app.pickFolder failed: %v", resp.Error)
	}
	if b.outDir != "/old" {
		t.Errorf("outDir = %q, want /old", b.outDir)
	}
}

func TestHistoryRPCs(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	hs, err := history.Open(filepath.Join(tmp, "history.db"))
	if err != nil {
		t.Fatalf("history.Open: %v", err)
	}
	defer hs.Close()

	var sink recordedSink
	b := New(config.Config{DataDir: tmp}, sink.Sink)
	b.History = hs
	b.emitter.MarkReady()

	call := func(method string, params any) RPCResponse {
		t.Helper()
		before := len(sink.events)
		b.HandleIPC(ipcRPC, rpc(t, method, params))
		if len(sink.events) != before+1 {
			t.Fatalf("%s: expected 1 response, got %d", method, len(sink.events)-before)
		}
		var resp RPCResponse
		if err := json.Unmarshal(sink.events[len(sink.events)-1].body, &resp); err != nil {
			t.Fatalf("%s: unmarshal response: %v", method, err)
		}
		if !resp.OK {
			t.Fatalf("%s failed: %s", method, resp.Error)
		}
		return resp
	}

	var added history.Record
	if err := json.Unmarshal(call(MethodHistoryAdd, HistoryParams{
		Title: "One", Caption: "caption one", Thumb: "https://i/one.jpg",
		URL: "https://v/1", Status: "starting", Folder: "/tmp",
	}).Result, &added); err != nil {
		t.Fatalf("decode added: %v", err)
	}
	if added.ID == 0 || added.Title != "One" || added.CreatedAt == "" ||
		added.Caption != "caption one" || added.Thumb != "https://i/one.jpg" {
		t.Fatalf("added = %+v", added)
	}

	var listed []history.Record
	if err := json.Unmarshal(call(MethodHistoryList, map[string]any{}).Result, &listed); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listed) != 1 || listed[0].ID != added.ID {
		t.Fatalf("listed = %+v", listed)
	}

	var updated history.Record
	if err := json.Unmarshal(call(MethodHistoryUpdate, HistoryParams{
		ID: added.ID, Title: "One", URL: "https://v/1", Status: "done", File: "/tmp/one.mp4",
	}).Result, &updated); err != nil {
		t.Fatalf("decode updated: %v", err)
	}
	if updated.Status != "done" || updated.File != "/tmp/one.mp4" || updated.CreatedAt != added.CreatedAt {
		t.Fatalf("updated = %+v", updated)
	}

	call(MethodHistoryDelete, HistoryDeleteParams{ID: added.ID})
	if got, err := hs.List(ctx); err != nil || len(got) != 0 {
		t.Fatalf("after delete list = %+v, err = %v", got, err)
	}

	for i := 0; i < 2; i++ {
		call(MethodHistoryAdd, HistoryParams{Title: "x", Status: "done"})
	}
	var cleared struct {
		Deleted int64 `json:"deleted"`
	}
	if err := json.Unmarshal(call(MethodHistoryClear, map[string]any{}).Result, &cleared); err != nil {
		t.Fatalf("decode clear: %v", err)
	}
	if cleared.Deleted != 2 {
		t.Fatalf("deleted = %d, want 2", cleared.Deleted)
	}
}

func TestHistoryUnavailable(t *testing.T) {
	var sink recordedSink
	b := New(config.Config{DataDir: t.TempDir()}, sink.Sink)
	b.emitter.MarkReady()
	b.HandleIPC(ipcRPC, rpc(t, MethodHistoryList, map[string]any{}))
	var resp RPCResponse
	_ = json.Unmarshal(sink.events[0].body, &resp)
	if resp.OK || !strings.Contains(resp.Error, "unavailable") {
		t.Fatalf("response = ok:%t err:%q, want unavailable", resp.OK, resp.Error)
	}
}

func TestDownloadPersistsHistory(t *testing.T) {
	tmp := t.TempDir()
	script := "#!/bin/sh\necho 'YTGUI_DONE: /tmp/out.mp4'\nexit 0\n"
	path := filepath.Join(tmp, "yt-dlp")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	hs, err := history.Open(filepath.Join(tmp, "history.db"))
	if err != nil {
		t.Fatalf("history.Open: %v", err)
	}
	defer hs.Close()

	events := make(chan recorded, 64)
	sink := func(event string, payload []byte) {
		events <- recorded{event, append([]byte(nil), payload...)}
	}
	b := New(config.Config{Bin: path, DataDir: tmp}, sink)
	b.History = hs
	b.emitter.MarkReady()
	b.HandleIPC(ipcRPC, rpc(t, MethodYtDownload, DownloadParams{
		URL: "https://example.test/v", Title: "Video One",
		Caption: "A video caption", Thumb: "https://i/one.jpg",
		Format: "best", OutDir: tmp,
	}))

	timeout := time.After(5 * time.Second)
	var done DownloadResult
	for done.JobID == "" {
		select {
		case ev := <-events:
			if ev.event != EventBus {
				continue
			}
			var env BusEnvelope
			if err := json.Unmarshal(ev.body, &env); err != nil {
				t.Fatalf("bus envelope: %v", err)
			}
			if env.Type == EventTypeDone {
				if err := json.Unmarshal(env.Properties, &done); err != nil {
					t.Fatalf("done: %v", err)
				}
			}
		case <-timeout:
			t.Fatal("timed out waiting for download.done")
		}
	}
	if done.HistoryID == 0 || done.Title != "Video One" || done.File != "/tmp/out.mp4" ||
		done.Caption != "A video caption" || done.Thumb != "https://i/one.jpg" {
		t.Fatalf("done = %+v", done)
	}
	recs, err := hs.List(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(recs) != 1 {
		t.Fatalf("history rows = %d, want 1", len(recs))
	}
	rec := recs[0]
	if rec.ID != done.HistoryID || rec.Title != "Video One" || rec.Status != "done" ||
		rec.File != "/tmp/out.mp4" || rec.Folder != tmp || rec.Format != "best" ||
		rec.Caption != "A video caption" || rec.Thumb != "https://i/one.jpg" {
		t.Fatalf("persisted = %+v", rec)
	}
}

func TestDeleteDownloadedFile(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	file := filepath.Join(tmp, "video.mp4")
	if err := os.WriteFile(file, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	hs, err := history.Open(filepath.Join(tmp, "history.db"))
	if err != nil {
		t.Fatalf("history.Open: %v", err)
	}
	defer hs.Close()
	rec, err := hs.Add(ctx, history.Record{
		Title: "Video", Status: "done", File: file, Folder: tmp,
	})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}

	var sink recordedSink
	b := New(config.Config{DataDir: tmp}, sink.Sink)
	b.History = hs
	b.emitter.MarkReady()
	resp := dispatch(t, b, &sink, MethodDownloadsDeleteFile, DownloadIDParams{ID: rec.ID})
	if !resp.OK {
		t.Fatalf("downloads.deleteFile failed: %s", resp.Error)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("file still exists: %v", err)
	}
	if _, err := hs.Get(ctx, rec.ID); !errors.Is(err, history.ErrNotFound) {
		t.Fatalf("history row error = %v, want ErrNotFound", err)
	}
}

func TestDeleteDownloadedFileRejectsOutsideFolder(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	outside := t.TempDir()
	file := filepath.Join(outside, "video.mp4")
	if err := os.WriteFile(file, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	hs, err := history.Open(filepath.Join(tmp, "history.db"))
	if err != nil {
		t.Fatalf("history.Open: %v", err)
	}
	defer hs.Close()
	rec, err := hs.Add(ctx, history.Record{
		Title: "Video", Status: "done", File: file, Folder: tmp,
	})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}

	var sink recordedSink
	b := New(config.Config{DataDir: tmp}, sink.Sink)
	b.History = hs
	b.emitter.MarkReady()
	resp := dispatch(t, b, &sink, MethodDownloadsDeleteFile, DownloadIDParams{ID: rec.ID})
	if resp.OK || !strings.Contains(resp.Error, "outside") {
		t.Fatalf("response = ok:%t err:%q, want outside error", resp.OK, resp.Error)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("outside file was removed: %v", err)
	}
	if _, err := hs.Get(ctx, rec.ID); err != nil {
		t.Fatalf("history row was removed: %v", err)
	}
}

func TestRevealPath(t *testing.T) {
	var sink recordedSink
	var got string
	b := New(config.Config{DataDir: t.TempDir()}, sink.Sink)
	b.AppWindow = &AppWindow{RevealPath: func(path string) error {
		got = path
		return nil
	}}
	b.emitter.MarkReady()
	resp := dispatch(t, b, &sink, MethodAppRevealPath, map[string]string{"path": "/tmp/video.mp4"})
	if !resp.OK {
		t.Fatalf("app.revealPath failed: %s", resp.Error)
	}
	if got != "/tmp/video.mp4" {
		t.Fatalf("revealed %q", got)
	}
}

func TestRemoveDownloadedFileRequiresFolder(t *testing.T) {
	file := filepath.Join(t.TempDir(), "video.mp4")
	if err := os.WriteFile(file, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := removeDownloadedFile(file, ""); err == nil || !strings.Contains(err.Error(), "folder") {
		t.Fatalf("error = %v, want missing folder", err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("file was removed: %v", err)
	}
}
