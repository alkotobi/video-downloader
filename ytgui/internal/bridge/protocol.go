// Package bridge connects the nativeView webview (JS) to the yt-dlp client and
// the operating system. It translates RPC requests from the UI into yt-dlp
// actions and app actions, and streams download progress events back to the UI.
package bridge

import "encoding/json"

// RPC method names. The frontend addresses handlers by these strings only.
const (
	MethodAppInfo       = "app.info"
	MethodAppOpenURL    = "app.openUrl"
	MethodAppOpenPath   = "app.openPath"
	MethodAppRevealPath = "app.revealPath"
	MethodAppPickFolder = "app.pickFolder"

	MethodHistoryList   = "history.list"
	MethodHistoryAdd    = "history.add"
	MethodHistoryUpdate = "history.update"
	MethodHistoryDelete = "history.delete"
	MethodHistoryClear  = "history.clear"

	MethodDownloadsDeleteFile = "downloads.deleteFile"

	MethodYtVersion  = "yt.version"
	MethodYtUpdate   = "yt.update"
	MethodYtSearch   = "yt.search"
	MethodYtList     = "yt.list"
	MethodYtFormats  = "yt.formats"
	MethodYtDownload = "yt.download"
	MethodYtCancel   = "yt.cancel"
)

// Event names emitted toward the webview over the nativeView bridge.
const (
	EventRPCResponse = "rpc:response"

	// EventBus is the single outbound event channel; its payload is a
	// {type, properties} envelope the frontend fans out by type.
	EventBus = "event"

	// Progress event type names, carried inside EventBus envelopes.
	EventTypeProgress = "download.progress"
	EventTypeDone     = "download.done"
)

// Inbound IPC event names sent by the webview.
const (
	ipcRPC     = "rpc"
	ipcUIReady = "ui.ready"
)

// RPCRequest is the envelope the webview sends: {id, method, params}.
type RPCRequest struct {
	ID     json.Number     `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// RPCResponse is the envelope sent back to the webview. Result is the raw JSON
// of the handler's return value, so callers can decode it into their own type.
type RPCResponse struct {
	ID     json.Number     `json:"id"`
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

// AppInfo is the payload of app.info.
type AppInfo struct {
	Version     string `json:"version"` // nativeview version
	YtVersion   string `json:"ytVersion"`
	Platform    string `json:"platform"`
	Title       string `json:"title"`
	OutDir      string `json:"outDir"`
	Format      string `json:"format"`
	SearchLimit int    `json:"searchLimit"`
	YtBinary    string `json:"ytBinary"`
	HasLocalYt  bool   `json:"hasLocalYt"`
}

// SearchParams is the payload of yt.search.
type SearchParams struct {
	Query string `json:"query"`
	N     int    `json:"n"`
}

// ListParams is the payload of yt.list.
type ListParams struct {
	URL string `json:"url"`
}

// FormatsParams is the payload of yt.formats.
type FormatsParams struct {
	URL string `json:"url"`
}

// DownloadParams is the payload of yt.download.
type DownloadParams struct {
	URL         string `json:"url"`
	Title       string `json:"title,omitempty"`
	Caption     string `json:"caption,omitempty"`
	Thumb       string `json:"thumb,omitempty"`
	Format      string `json:"format,omitempty"`
	OutDir      string `json:"outDir,omitempty"`
	OutTemplate string `json:"outTemplate,omitempty"`
	// Playlist: true forces downloading every entry, false forces a single
	// item, nil leaves yt-dlp defaulting.
	Playlist *bool `json:"playlist,omitempty"`
}

// DownloadResult is the terminal payload of the download.done event.
type DownloadResult struct {
	JobID     string `json:"jobId"`
	Status    string `json:"status"`
	File      string `json:"file,omitempty"`
	Err       string `json:"error,omitempty"`
	HistoryID int64  `json:"historyId,omitempty"`
	Title     string `json:"title,omitempty"`
	Caption   string `json:"caption,omitempty"`
	Thumb     string `json:"thumb,omitempty"`
	URL       string `json:"url,omitempty"`
	Folder    string `json:"folder,omitempty"`
	Format    string `json:"format,omitempty"`
}

// CancelParams is the payload of yt.cancel.
type CancelParams struct {
	JobID string `json:"jobId"`
}

// HistoryParams is the payload of history.add and history.update. For update,
// ID selects the row and the remaining fields replace the stored values.
type HistoryParams struct {
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Caption string `json:"caption"`
	Thumb   string `json:"thumb"`
	URL     string `json:"url"`
	File    string `json:"file"`
	Folder  string `json:"folder"`
	Format  string `json:"format"`
	Status  string `json:"status"`
	Error   string `json:"error"`
}

// HistoryDeleteParams is the payload of history.delete.
type HistoryDeleteParams struct {
	ID int64 `json:"id"`
}

// DownloadIDParams selects one persisted download for a file action.
type DownloadIDParams struct {
	ID int64 `json:"id"`
}

// VersionResult is the payload of yt.version.
type VersionResult struct {
	Connected bool   `json:"connected"`
	Version   string `json:"version,omitempty"`
	Error     string `json:"error,omitempty"`
}

// BusEnvelope is an outbound event payload sent over EventBus.
type BusEnvelope struct {
	Type       string          `json:"type"`
	Properties json.RawMessage `json:"properties"`
}
