// Package bridge wires the nativeView webview to the yt-dlp client and native
// window actions. New assembles the bridge; the handlers it registers translate
// RPC requests from the UI into yt-dlp invocations and app actions, and the
// background job streams download progress events back to the UI.
package bridge

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"runtime"
	"sync"
	"time"

	"ytgui/internal/config"
	"ytgui/internal/history"
	"ytgui/internal/yt"
)

// handler turns an RPC request into a result value; it must return a typed
// error on failure so dispatch can map it to a response.
type handler func(ctx context.Context, req *RPCRequest, params json.RawMessage) (any, error)

// Bridge ties the webview to the yt-dlp client and native window actions.
type Bridge struct {
	client      *yt.Client
	emitter     *Emitter
	info        AppInfo
	outDir      string
	format      string
	outTemplate string
	searchLimit int

	mu     sync.Mutex
	jobs   map[string]*yt.Job
	nextID int

	// AppWindow holds native window capabilities used by app.* handlers.
	AppWindow *AppWindow
	// History is the persistent download history. Nil disables persistence.
	History *history.Store

	sink     func(event string, payload []byte)
	handlers map[string]handler
	logf     func(string, ...any)
}

// New assembles a Bridge from a runtime Config and an emit sink that forwards
// events to the webview.
func New(cfg config.Config, emit func(event string, payload []byte)) *Bridge {
	b := &Bridge{
		client:      yt.New(cfg.YTConfig()),
		emitter:     NewEmitter(emit),
		outDir:      cfg.OutDir,
		format:      cfg.Format,
		outTemplate: cfg.OutTemplate,
		searchLimit: cfg.SearchLimit,
		jobs:        map[string]*yt.Job{},
		handlers:    map[string]handler{},
		logf:        func(string, ...any) {},
	}
	if cfg.Verbose {
		b.logf = log.Printf
	}
	b.emitter.logf = b.logf
	b.info = b.buildInfo(cfg)
	b.register(cfg)
	return b
}

func (b *Bridge) debugf(format string, args ...any) { b.logf(format, args...) }

// MarkReady flushes any events queued before the UI signalled ready.
func (b *Bridge) MarkReady() { b.emitter.MarkReady() }

// Close flushes any buffered events and stops the emitter. It is safe to call
// multiple times; call it once on shutdown.
func (b *Bridge) Close() { b.emitter.Close() }

// AppWindow bundles the native window actions the app.* handlers need. It is
// injected so the bridge stays free of the nativeView dependency and is testable.
type AppWindow struct {
	// OpenURL opens a URL in the system default browser.
	OpenURL func(url string) error
	// OpenPath opens a file/folder in the system file manager / default app.
	OpenPath func(path string) error
	// RevealPath selects a file in the system file manager (Finder on macOS).
	RevealPath func(path string) error
	// PickFolder opens a native folder chooser. It returns ("", nil) when the
	// user cancels and a wrapped error when the chooser cannot be shown.
	PickFolder func(ctx context.Context) (string, error)
}

// register wires the RPC handlers.
func (b *Bridge) register(cfg config.Config) {
	b.handlers[MethodAppInfo] = b.handleInfo
	b.handlers[MethodAppOpenURL] = b.handleOpenURL
	b.handlers[MethodAppOpenPath] = b.handleOpenPath
	b.handlers[MethodAppRevealPath] = b.handleRevealPath
	b.handlers[MethodAppPickFolder] = b.handlePickFolder
	b.handlers[MethodHistoryList] = b.handleHistoryList
	b.handlers[MethodHistoryAdd] = b.handleHistoryAdd
	b.handlers[MethodHistoryUpdate] = b.handleHistoryUpdate
	b.handlers[MethodHistoryDelete] = b.handleHistoryDelete
	b.handlers[MethodHistoryClear] = b.handleHistoryClear
	b.handlers[MethodDownloadsDeleteFile] = b.handleDeleteDownloadedFile
	b.handlers[MethodYtVersion] = b.handleVersion
	b.handlers[MethodYtUpdate] = b.handleUpdate
	b.handlers[MethodYtSearch] = b.handleSearch
	b.handlers[MethodYtList] = b.handleList
	b.handlers[MethodYtFormats] = b.handleFormats
	b.handlers[MethodYtDownload] = b.handleDownload
	b.handlers[MethodYtCancel] = b.handleCancel
}

func (b *Bridge) buildInfo(cfg config.Config) AppInfo {
	return AppInfo{
		Platform:    runtimePlatform(),
		Title:       cfg.Title,
		OutDir:      b.outDir,
		Format:      b.format,
		SearchLimit: b.searchLimit,
	}
}

// HandleIPC is the nativeView OnMessage callback. It unmarshals the bridge
// event and dispatches RPC requests and ui.ready signals.
func (b *Bridge) HandleIPC(event string, body []byte) {
	b.debugf("bridge: ipc event=%s bytes=%d", event, len(body))
	switch event {
	case ipcRPC:
		payload := rpcPayload(body)
		if len(payload) != len(body) {
			b.debugf("bridge: rpc wire unwrapped bytes=%d", len(payload))
		}
		var req RPCRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			b.debugf("bridge: malformed rpc: %v", err)
			b.respond(json.Number("0"), false, nil, "malformed rpc: "+err.Error())
			return
		}
		b.debugf("bridge: rpc method=%s id=%s params=%s", req.Method, req.ID, abbrev(string(req.Params), 512))
		b.dispatch(req)
	case ipcUIReady:
		b.debugf("bridge: ui ready")
		b.MarkReady()
	default:
		b.debugf("bridge: ignored ipc event=%s", event)
	}
}

func rpcPayload(body []byte) []byte {
	var wire struct {
		Data json.RawMessage `json:"d"`
	}
	if err := json.Unmarshal(body, &wire); err != nil || len(wire.Data) == 0 {
		return body
	}
	return wire.Data
}

func abbrev(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func (b *Bridge) dispatch(req RPCRequest) {
	h, ok := b.handlers[req.Method]
	if !ok {
		b.debugf("bridge: no handler for %s", req.Method)
		b.respond(req.ID, false, nil, fmt.Sprintf("no handler for %q", req.Method))
		return
	}
	// Non-download handlers get a generous per-request timeout; long-lived
	// handlers (yt.download) ignore this and detach their own background
	// context so the job survives the brief RPC call.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	b.debugf("bridge: dispatch %s id=%s", req.Method, req.ID)
	started := time.Now()
	result, err := h(ctx, &req, req.Params)
	if err != nil {
		b.debugf("bridge: %s failed after %s: %v", req.Method, time.Since(started), err)
		b.respond(req.ID, false, nil, err.Error())
		return
	}
	b.debugf("bridge: %s ok after %s", req.Method, time.Since(started))
	b.respond(req.ID, true, result, "")
}

func (b *Bridge) respond(id json.Number, ok bool, result any, errMsg string) {
	resp := RPCResponse{ID: id, OK: ok, Error: errMsg}
	if result != nil {
		if raw, err := json.Marshal(result); err == nil {
			resp.Result = raw
		}
	}
	raw, err := json.Marshal(resp)
	if err != nil {
		b.debugf("bridge: marshal response failed: %v", err)
		return
	}
	b.debugf("bridge: respond id=%s ok=%t error=%q bytes=%d", id, ok, errMsg, len(raw))
	b.emitter.Emit(EventRPCResponse, raw)
}

// emitBusType forwards a typed event to the webview.
func (b *Bridge) emitBusType(t string, props any) {
	b.debugf("bridge: bus event=%s", t)
	b.emitter.EmitBus(t, props)
}

// runtimePlatform returns the OS/arch string for the UI header.
func runtimePlatform() string {
	return fmt.Sprintf("%s/%s", runtime.GOOS, runtime.GOARCH)
}
