# ytgui — a native YouTube downloader on yt-dlp

`ytgui` is a small cross-platform desktop GUI built with [nativeView](../../nativeView)
that wraps [yt-dlp](https://github.com/yt-dlp/yt-dlp) to browse and download
YouTube media. It mirrors the architecture of the `brain/chat` desktop app: a Go
backend that execs yt-dlp as a child process, and a native webview UI served
from an embedded loopback HTTP server.

It supports the three main workflows:

1. **Browse** — search the web for videos/channels/playlists, or paste a link,
   then pick an item (or a whole playlist) and choose its format.
2. **Paste a link** — drop a `watch?v=…`, channel, or playlist URL and download
   one item or the whole playlist.
3. **Download a playlist** — every entry of a browsed or pasted playlist in one
   queue.

Use the **Save to → Choose…** button in the top bar to pick a destination folder
for the current session. Downloads use that folder until you change it.

Completed and failed downloads are persisted in SQLite at
`<data-dir>/history.db`. The **Downloaded** tab shows completed files with their
thumbnail and caption; each card can open the file, show it in Finder/Files, or
delete the file from disk (which also removes its history row). The History tab
keeps the full activity log, where an entry can be removed without touching the
file, or the whole list cleared. Older YouTube history rows without a stored
thumbnail are backfilled with a derived thumbnail on launch. Downloads left
running when the app exits are marked `interrupted` on the next launch.

## Why this shape

- **yt-dlp is child-only.** The Go `yt` package never imports the bridge/UI
  layers; it just execs yt-dlp with an argv slice (never a shell), passing URLs
  after `--`.
- **No Python runtime.** On first launch the standalone yt-dlp binary is
  downloaded into `data/bin/yt-dlp/`; on a machine with yt-dlp on `PATH` it is
  used instead.
- **No API key.** Browsing uses `yt-dlp -J --flat-playlist` only — no YouTube
  Data API key or credentials.
- **Cancel kills the whole process group.** A cancelled download kills yt-dlp
  and its `ffmpeg` children via a negative PID signal on unix; on non-unix it is
  a guarded no-op.

## Build

```sh
# 1. Build the native webview shared library once (the shared lib is reused from
#    the parent nativeView checkout).
make nv-lib
make build          # -> bin/ytgui   (builds the GUI)
make test vet check-lines
```

`make build` sets `CGO_LDFLAGS` to link the prebuilt `libnativeview` and an
rpath so the binary runs in place. It targets macOS (the nativeView GUI
build path on this machine); `Webview2` and WebviewGTK are out of scope for v1.

## Run

```sh
# Uses the app data dir next to the binary for both the fetched binary and
# downloads. `--datadir ~` points downloads at your home folder.
DYLD_LIBRARY_PATH=$PWD/../../nativeView/build-go-shared ./bin/ytgui --datadir ~
```

Flags (all overridable by `YTGUI_*` env vars); run `./bin/ytgui --help` for the
full list:

| Flag | Env | Default | Meaning |
|---|---|---|---|
| `--data-dir` | `YTGUI_DATA_DIR` | `./data` next to the binary | holds the binary, `downloads/`, and `history.db` |
| `--yt-dlp` | `YTGUI_YTDLP` | `yt-dlp` on PATH | override the binary path |
| `--format` | `YTGUI_FORMAT` | `bestvideo+bestaudio/best` | default format selector |
| `--ui-port` | `YTGUI_UI_PORT` | random free | embedded UI port (loopback) |
| `--open` | `YTGUI_DEVTOOLS` | off | open the WebView inspector |
| `--verbose` | `YTGUI_VERBOSE` | off | debug logs in terminal + webview console |

### Debugging the UI

Run with `--verbose` (and `--open` to see the console) to trace every button
press, RPC request/response, and download event:

```sh
DYLD_LIBRARY_PATH=$PWD/../../nativeView/build-go-shared ./bin/ytgui --verbose --open
```

The Go backend logs each `bridge: ipc ...`, `bridge: rpc ...`, and emitted bus
event to stderr. The webview URL gets `?debug=1`, so the JS layer logs
`[ytgui:click]`, `[ytgui:rpc]`, `[ytgui:bus]`, `[ytgui:status]`, and per-feature
entries to the WebView console.

## Layout

```
cmd/ytgui/            entry point (bootstrap) + platform openers
internal/yt/          yt-dlp client: binary resolution, args, parsing, progress
internal/config/      config from flags + env
internal/history/     SQLite-backed download history store
internal/uiserver/    loopback-only static server
internal/bridge/      nativeView IPC ↔ handlers, emitter, job bookkeeping
static/               embedded HTML/CSS/JS webview UI
```

## Safety

- No secrets ever reach the webview; the UI talks to Go only through the
  nativeView IPC bridge.
- All URLs and filenames go into an argv slice, never a shell string.
- Downloads resolve their final path inside the target folder with a `..`
  traversal guard.
- **Delete file** only removes a regular file recorded inside its saved download
  folder, then deletes the matching history row.
- Cancellation is idempotent and kills the process group.

## Verify

```sh
make test                                  # app + JS tests, no network
make vet check-lines                       # static checks + file-size rule
YTGUI_LIVE=1 go test -run TestLive ./internal/yt/   # real yt-dlp + network
```

## Status

v1: working on macOS with the nativeView GUI build. Download history is durable
in SQLite. Windows/Linux headless building (without the GUI window) is supported
by the same code, but the native opener is a no-op outside unix.
