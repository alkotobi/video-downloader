# mdl — Media Downloader CLI: Complete Design Specification

> Working name: **mdl** (rename freely). Language: **Go (1.22+)**.
> Audience: any junior/mid developer who must implement the tool from this document alone.
> Status: v1 design. Every section is normative unless marked *(optional)*.

---

## Table of Contents

1. Overview and goals
2. Non-goals and legal notice
3. Technology choices
4. High-level architecture
5. Repository layout
6. Core data models
7. Extractor system (how sites are added)
8. HTTP client layer
9. Cookies, login and authentication
10. Downloader engine
11. HLS support
12. DASH support
13. Format selection
14. Output naming templates
15. Muxer / post-processing (ffmpeg)
16. Subtitles, thumbnails, metadata
17. CLI specification (commands and flags)
18. Configuration file
19. Download archive
20. Progress UI and logging
21. Error handling and exit codes
22. Concurrency model
23. Testing strategy
24. Security considerations
25. Build, release and self-update
26. Implementation phases and milestones
27. Guide: writing a new extractor
28. Site notes: direct files, Facebook, YouTube
29. Acceptance criteria / definition of done
30. Appendix: dependencies, glossary, example sessions

---

## 1. Overview and goals

`mdl` is a command-line program that takes one or more URLs, finds the media behind them (video, audio, images), lets the user choose a quality/format, downloads it, merges streams if needed, and writes a properly named file.

**Goals**

- G1. Adding support for a new website = adding **one file** in `internal/extractors/` and nothing else.
- G2. Single static binary, no runtime dependencies except optional `ffmpeg`.
- G3. Cross-platform: Linux, macOS, Windows (amd64 + arm64).
- G4. Reliable downloads: resume, retries with backoff, parallel segments.
- G5. Scriptable: JSON output, stable exit codes, no prompts when `--no-interactive`.
- G6. Testable offline: every extractor is tested against saved fixtures (no network in CI).
- G7. Fast to fix: when a site changes, a developer updates the extractor + fixture only.

**Primary user stories**

| ID | Story |
|----|-------|
| U1 | `mdl <url>` downloads the best quality to the current directory. |
| U2 | `mdl -F <url>` lists all formats without downloading. |
| U3 | `mdl -f "bestvideo[height<=720]+bestaudio" <url>` picks formats by rule. |
| U4 | `mdl -a urls.txt` downloads many URLs. |
| U5 | `mdl --cookies-from-browser firefox <url>` uses browser login for private content. |
| U6 | `mdl --json <url>` prints metadata as JSON for scripts. |
| U7 | Interrupted download resumes automatically on re-run. |
| U8 | A playlist/channel URL downloads every item. |

---

## 2. Non-goals and legal notice

**Non-goals (v1):** GUI; DRM circumvention (Widevine/PlayReady/FairPlay) — encrypted DRM streams are detected and reported as unsupported; live-stream recording of multi-hour streams with rewind *(optional later)*; a hosted service; transcoding beyond what ffmpeg remux provides.

**Legal notice (must appear in README and `--help` footer):**
Downloading content may violate a website's Terms of Service and copyright law. The tool is intended for personal archiving, content the user owns, and content licensed for download. The user is responsible for compliance. The project must **not** implement DRM circumvention.

---

## 3. Technology choices

| Concern | Choice | Reason |
|---|---|---|
| Language | Go 1.22+ | Static binary, cross-compile, great stdlib, goroutines |
| CLI framework | `github.com/spf13/cobra` + `pflag` | Standard, subcommands, completion generation |
| Config | `github.com/spf13/viper` *or* hand-rolled TOML via `github.com/pelletier/go-toml/v2` | Prefer go-toml (fewer magic behaviors) |
| HTML parsing | `github.com/PuerkitoBio/goquery` (+ `golang.org/x/net/html`) | CSS selectors for extractors |
| JSON path | `github.com/tidwall/gjson` | Fast, forgiving access to messy JSON |
| JS evaluation (YouTube signatures) | `github.com/dop251/goja` | Pure-Go JS engine, no cgo |
| Progress bars | `github.com/vbauerster/mpb/v8` | Multi-bar, concurrent-safe |
| Colored output | `github.com/fatih/color` | Simple |
| Cookie jar | `net/http/cookiejar` + custom Netscape-file loader | Standard |
| Browser cookie import | `github.com/browserutils/kooky` | Reads Chrome/Firefox/Edge/Safari stores |
| Logging | stdlib `log/slog` | Structured, levels |
| Testing | stdlib `testing` + `github.com/stretchr/testify` | Fixtures + asserts |
| Lint | `golangci-lint` | CI gate |
| Release | `goreleaser` | Multi-OS archives, checksums |
| External tool | `ffmpeg` (optional but strongly recommended) | Mux/convert |

**Rules**
- No cgo. Everything must build with `CGO_ENABLED=0`.
- Pin dependencies in `go.mod`; run `go mod tidy` in CI.
- Do not add a dependency for something the stdlib does in <50 lines.

---

## 4. High-level architecture

```
                 ┌─────────┐
  user input ──▶ │   CLI   │  parse flags, load config
                 └────┬────┘
                      ▼
                 ┌─────────┐
                 │ Router  │  URL → matching Extractor (registry)
                 └────┬────┘
                      ▼
                 ┌───────────┐     uses     ┌─────────────┐
                 │ Extractor │ ───────────▶ │ HTTP Client │ (cookies, retry, proxy)
                 └────┬──────┘              └─────────────┘
                      ▼  MediaInfo (+ Formats)
                 ┌───────────────┐
                 │FormatSelector │  apply -f expression
                 └────┬──────────┘
                      ▼  []Format (chosen)
                 ┌────────────┐   HLS/DASH/HTTP protocol drivers
                 │ Downloader │ ─────────────────────────────▶ temp files
                 └────┬───────┘
                      ▼
                 ┌────────┐
                 │ Muxer  │  ffmpeg merge / remux / embed
                 └────┬───┘
                      ▼
                 final file (template-named) + archive entry
```

**Pipeline stages are separate packages with narrow interfaces** so each can be tested in isolation.

**Data flow contract**
1. Router returns an `Extractor` or `ErrUnsupportedURL`.
2. Extractor returns `*Result` — either a single `MediaInfo` or a `Playlist` of entries (each entry is a URL to re-route, or a ready `MediaInfo`).
3. Selector reduces `MediaInfo.Formats` to a `Selection` (one or more formats to download and merge).
4. Downloader downloads each selected format to `<tmpdir>/<id>.<fmtid>.part` and renames to `.<ext>` on success.
5. Muxer merges when the selection has separate video+audio, optionally embeds subs/thumbnail/metadata.
6. Archive records the finished ID.

---

## 5. Repository layout

```
mdl/
├── cmd/
│   └── mdl/
│       └── main.go                  # tiny: calls cli.Execute()
├── internal/
│   ├── cli/
│   │   ├── root.go                  # cobra root, global flags
│   │   ├── download.go              # default action
│   │   ├── formats.go               # -F listing
│   │   ├── extractors_cmd.go        # `mdl extractors`
│   │   ├── update.go                # `mdl update`
│   │   ├── version.go
│   │   └── flags.go                 # flag structs -> Options
│   ├── config/
│   │   ├── config.go                # load/merge file+env+flags
│   │   └── defaults.go
│   ├── core/
│   │   ├── types.go                 # MediaInfo, Format, Subtitle, Playlist...
│   │   ├── errors.go                # typed errors
│   │   ├── options.go               # Options struct
│   │   └── pipeline.go              # orchestrates stages
│   ├── extractor/
│   │   ├── extractor.go             # interface + registry
│   │   ├── registry.go
│   │   └── helpers.go               # shared parsing helpers
│   ├── extractors/                  # ONE FILE PER SITE
│   │   ├── all.go                   # blank imports of every site file
│   │   ├── direct.go                # plain .mp4/.mp3 links
│   │   ├── generic_html.go          # <video>/og:video fallback
│   │   ├── facebook.go
│   │   ├── youtube.go
│   │   └── ...
│   ├── httpx/
│   │   ├── client.go                # shared client
│   │   ├── retry.go
│   │   ├── ratelimit.go
│   │   ├── cookies.go
│   │   └── useragent.go
│   ├── download/
│   │   ├── downloader.go            # dispatch by protocol
│   │   ├── http.go                  # range/resume
│   │   ├── hls.go
│   │   ├── dash.go
│   │   ├── segments.go              # parallel segment worker pool
│   │   └── crypto.go                # AES-128 for HLS
│   ├── manifest/
│   │   ├── m3u8/                    # parser
│   │   └── mpd/                     # parser
│   ├── selector/
│   │   ├── parser.go                # -f expression parser
│   │   ├── eval.go
│   │   └── sort.go                  # quality ranking
│   ├── template/
│   │   └── template.go              # output template engine
│   ├── mux/
│   │   └── ffmpeg.go
│   ├── archive/
│   │   └── archive.go
│   ├── ui/
│   │   ├── progress.go
│   │   └── logger.go
│   └── jsrt/
│       └── goja.go                  # JS helper for signature solving
├── testdata/
│   ├── fixtures/<site>/<case>.{html,json,m3u8,mpd}
│   └── golden/<site>/<case>.json    # expected MediaInfo
├── docs/
│   ├── WRITING_EXTRACTORS.md
│   └── FORMAT_SELECTION.md
├── scripts/
│   └── new_extractor.sh             # scaffold generator
├── .golangci.yml
├── .goreleaser.yaml
├── Makefile
├── go.mod
└── README.md
```

---

## 6. Core data models

File: `internal/core/types.go`. All fields exported, JSON tags provided (these are the `--json` output schema).

```go
package core

import "time"

// Protocol describes how a Format's bytes are fetched.
type Protocol string

const (
    ProtoHTTPS Protocol = "https" // single file via HTTP(S)
    ProtoHLS   Protocol = "hls"   // .m3u8
    ProtoDASH  Protocol = "dash"  // .mpd
)

// MediaType of a format.
type MediaType string

const (
    MediaVideoAudio MediaType = "av"    // muxed: both in one stream
    MediaVideoOnly  MediaType = "video"
    MediaAudioOnly  MediaType = "audio"
    MediaImage      MediaType = "image"
)

type Format struct {
    ID         string            `json:"format_id"`            // unique within a MediaInfo, e.g. "hd", "137", "hls-720"
    URL        string            `json:"url"`                  // media URL or manifest URL
    Protocol   Protocol          `json:"protocol"`
    Type       MediaType         `json:"type"`
    Ext        string            `json:"ext"`                  // container: mp4, webm, m4a, mp3...
    VCodec     string            `json:"vcodec,omitempty"`     // "avc1.64001f", "vp9", "none"
    ACodec     string            `json:"acodec,omitempty"`     // "mp4a.40.2", "opus", "none"
    Width      int               `json:"width,omitempty"`
    Height     int               `json:"height,omitempty"`
    FPS        float64           `json:"fps,omitempty"`
    VBitrate   int               `json:"vbr,omitempty"`        // kbps
    ABitrate   int               `json:"abr,omitempty"`        // kbps
    TBitrate   int               `json:"tbr,omitempty"`        // total kbps
    SampleRate int               `json:"asr,omitempty"`
    Filesize   int64             `json:"filesize,omitempty"`   // exact bytes, 0 = unknown
    FilesizeApprox int64         `json:"filesize_approx,omitempty"`
    Language   string            `json:"language,omitempty"`   // BCP-47
    Note       string            `json:"format_note,omitempty"`// "720p", "DASH audio"
    Headers    map[string]string `json:"http_headers,omitempty"` // extra headers required to fetch
    Preference int               `json:"preference,omitempty"` // extractor hint; higher = better
    // DASH/HLS extras
    Segments   []Segment         `json:"-"`                    // optional pre-resolved segment list
    Encryption *Encryption       `json:"-"`
}

type Segment struct {
    URL      string
    Duration float64 // seconds
    ByteRange *ByteRange
    Index    int
}

type ByteRange struct{ Offset, Length int64 }

type Encryption struct {
    Method string // "AES-128" | "NONE"; anything else => ErrDRM
    KeyURL string
    IV     []byte // nil => derive from segment sequence number
}

type Subtitle struct {
    Lang string `json:"lang"`
    Ext  string `json:"ext"`  // vtt, srt, ass, ttml
    URL  string `json:"url"`
    Name string `json:"name,omitempty"`
    Auto bool   `json:"auto,omitempty"` // auto-generated
}

type Thumbnail struct {
    URL    string `json:"url"`
    Width  int    `json:"width,omitempty"`
    Height int    `json:"height,omitempty"`
}

type MediaInfo struct {
    ID          string                `json:"id"`           // site-unique id
    Extractor   string                `json:"extractor"`    // "youtube"
    WebpageURL  string                `json:"webpage_url"`
    Title       string                `json:"title"`
    Description string                `json:"description,omitempty"`
    Uploader    string                `json:"uploader,omitempty"`
    UploaderID  string                `json:"uploader_id,omitempty"`
    UploadDate  string                `json:"upload_date,omitempty"` // YYYYMMDD
    Duration    time.Duration         `json:"duration,omitempty"`
    ViewCount   int64                 `json:"view_count,omitempty"`
    Formats     []Format              `json:"formats"`
    Subtitles   map[string][]Subtitle `json:"subtitles,omitempty"` // key = lang
    Thumbnails  []Thumbnail           `json:"thumbnails,omitempty"`
    IsLive      bool                  `json:"is_live,omitempty"`
    AgeLimit    int                   `json:"age_limit,omitempty"`
    Extra       map[string]any        `json:"extra,omitempty"`     // site-specific
}

// Result is what an extractor returns.
type Result struct {
    Single   *MediaInfo
    Playlist *Playlist
}

type Playlist struct {
    ID      string
    Title   string
    Entries []Entry
}

// Entry is either a ready MediaInfo or a URL that must be re-routed.
type Entry struct {
    URL   string      // route again (lazy)
    Info  *MediaInfo  // or already extracted
    Index int
}
```

**Invariants (validated by `MediaInfo.Validate()` after every extraction)**
- `ID` and `Title` non-empty (fallback title = ID).
- At least one format, unless `IsLive` with an error explaining.
- Every `Format.ID` unique; every `Format.URL` an absolute URL.
- If `Type == av`, both codecs not `"none"` (or unknown); if `video`, `ACodec == "none"`; if `audio`, `VCodec == "none"`.
- `UploadDate` matches `^\d{8}$` or empty.

---

## 7. Extractor system (how sites are added)

### 7.1 Interface

File: `internal/extractor/extractor.go`

```go
package extractor

type Extractor interface {
    // Name is a lowercase unique key: "youtube", "facebook", "direct".
    Name() string

    // Match reports whether this extractor handles the URL. MUST be pure and fast
    // (no network). Use host + path regexes.
    Match(u *url.URL) bool

    // Extract does all network work and returns metadata + formats.
    // Must honor ctx cancellation. Must use deps.HTTP for every request.
    Extract(ctx context.Context, rawURL string, deps *Deps) (*core.Result, error)
}

// Deps is injected so extractors are testable (fake HTTP in tests).
type Deps struct {
    HTTP    *httpx.Client
    Options *core.Options
    Log     *slog.Logger
    JS      *jsrt.Runtime  // lazily created
}
```

Optional capability interfaces (extractor implements if it needs them):

```go
type Suspender interface{ Suspect(u *url.URL) int }      // score 0-100 for fuzzy matching (generic extractor)
type LoginRequired interface{ NeedsLogin() bool }
type Describer interface{ Describe() string }             // shown in `mdl extractors`
```

### 7.2 Registry and self-registration

```go
// internal/extractor/registry.go
var (
    mu       sync.RWMutex
    registry []Extractor
)

func Register(e Extractor) {
    mu.Lock(); defer mu.Unlock()
    for _, x := range registry {
        if x.Name() == e.Name() { panic("duplicate extractor: " + e.Name()) }
    }
    registry = append(registry, e)
}

func Route(u *url.URL) (Extractor, error) {
    mu.RLock(); defer mu.RUnlock()
    for _, e := range registry {            // registration order = priority
        if e.Name() == "generic" { continue }
        if e.Match(u) { return e, nil }
    }
    if g := byName("generic"); g != nil && g.Match(u) { return g, nil }
    return nil, core.ErrUnsupportedURL
}
```

Each site file registers itself:

```go
// internal/extractors/example.go
package extractors

func init() { extractor.Register(&exampleSite{}) }
```

`internal/extractors/all.go` is **generated or hand-maintained** and only contains blank imports **if** extractors live in sub-packages. Because all extractors are in the same package `extractors`, `init()` functions run automatically when `cli` imports `_ "…/internal/extractors"`. **Adding a site = add a file. No other edit.**

### 7.3 Routing rules
1. Normalize URL: lowercase host, strip `www.`/`m.`/`mobile.` prefixes for matching only, follow no redirects at this stage.
2. First extractor whose `Match` returns true wins (registration order = Go file-name order within `init`, so name files carefully; site-specific before generic).
3. `direct` extractor matches by extension: `.mp4 .webm .mkv .mov .mp3 .m4a .ogg .wav .flac .m3u8 .mpd`.
4. `generic_html` is the last-resort: fetches the page and looks for `og:video`, `<video><source>`, `<meta twitter:player:stream>`, JSON-LD `VideoObject`, and embedded `.m3u8/.mp4` URLs.
5. Short-link expansion (`fb.watch`, `youtu.be`): extractor performs its own redirect resolution using `deps.HTTP.ResolveRedirect(ctx, url)`.

### 7.4 Helpers (`internal/extractor/helpers.go`)
Implement and unit-test:

- `SearchRegex(pattern, text string, group int) (string, bool)`
- `ParseJSONFromHTML(html, startMarker string) (gjson.Result, error)` — find `var x = {...};` with balanced-brace scanning (not regex).
- `OGMeta(doc *goquery.Document, prop string) string`
- `AbsURL(base, ref string) string`
- `CleanHTMLText(s string) string` — decode entities, trim.
- `ParseDuration(s string) time.Duration` — accepts `1:23:45`, `PT1H23M45S`, `5025`.
- `ParseDate(s string) string` — to `YYYYMMDD`.
- `SizeFromString("12.3 MB") int64`.
- `UnescapeJSONString(s string) string` — for Facebook-style `\u0025` escapes.

### 7.5 Extractor contract (checklist for reviewers)
- [ ] `Match` has no I/O.
- [ ] Uses only `deps.HTTP`.
- [ ] Returns typed errors (`ErrLoginRequired`, `ErrGeoBlocked`, `ErrNotFound`, `ErrDRM`, `ErrRateLimited`, `ErrExtractor`).
- [ ] Sets `Format.Headers` (Referer/Origin/UA) when the CDN demands them.
- [ ] Has fixtures + golden test.
- [ ] Has a doc-comment listing supported URL shapes.
- [ ] No global mutable state.

---

## 8. HTTP client layer

File: `internal/httpx/client.go`

```go
type Client struct {
    hc        *http.Client
    jar       http.CookieJar
    ua        string
    headers   map[string]string       // defaults for all requests
    limiter   *rate.Limiter           // golang.org/x/time/rate, per-host map
    maxRetry  int
    log       *slog.Logger
}

func New(opts Config) (*Client, error)

func (c *Client) Get(ctx, url string, ro ...ReqOpt) (*Response, error)
func (c *Client) Post(ctx, url string, body io.Reader, ro ...ReqOpt) (*Response, error)
func (c *Client) GetString(ctx, url string, ro ...ReqOpt) (string, error)
func (c *Client) GetJSON(ctx, url string, out any, ro ...ReqOpt) error
func (c *Client) GetDoc(ctx, url string, ro ...ReqOpt) (*goquery.Document, error)
func (c *Client) Head(ctx, url string, ro ...ReqOpt) (*Response, error)
func (c *Client) ResolveRedirect(ctx, url string) (string, error)
func (c *Client) Stream(ctx, url string, rng *ByteRange, ro ...ReqOpt) (*http.Response, error) // for downloader

// ReqOpt functional options
func WithHeader(k, v string) ReqOpt
func WithHeaders(map[string]string) ReqOpt
func WithReferer(u string) ReqOpt
func WithQuery(url.Values) ReqOpt
func WithTimeout(time.Duration) ReqOpt
func WithNoCache() ReqOpt
```

### 8.1 Transport settings
- `http.Transport` with `ForceAttemptHTTP2: true`, `MaxIdleConnsPerHost: 16`, `TLSHandshakeTimeout: 15s`, `ResponseHeaderTimeout: 30s`, `IdleConnTimeout: 90s`.
- Automatic gzip/br decoding (use `github.com/andybalholm/brotli` for `br`).
- Proxy: `--proxy` supports `http://`, `https://`, `socks5://`, `socks5h://` (use `golang.org/x/net/proxy` for socks). Env `HTTP_PROXY` honored when flag absent.
- `--source-address <ip>` binds the local address (custom `net.Dialer.LocalAddr`).
- `--no-check-certificate` sets `InsecureSkipVerify` (print a warning).
- `--force-ipv4` / `--force-ipv6` via dialer network `tcp4`/`tcp6`.
- Redirects: follow up to 10; keep cookies; strip `Authorization` on cross-host redirect.

### 8.2 Default headers
```
User-Agent: <rotating realistic desktop UA, configurable via --user-agent>
Accept: text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8
Accept-Language: en-US,en;q=0.9
Accept-Encoding: gzip, deflate, br
```
Extractors may override per request. `--add-header "Key: Value"` (repeatable) adds global headers.

### 8.3 Retry policy (`retry.go`)
- Retry on: network errors (timeouts, resets, EOF mid-body), HTTP 408, 425, 429, 500, 502, 503, 504.
- **Never** retry: 400, 401, 403 (except one retry with refreshed headers if the extractor opts in), 404, 410, 451.
- Exponential backoff with full jitter: `sleep = rand(0, min(cap, base * 2^attempt))`, `base=500ms`, `cap=30s`.
- Honor `Retry-After` (seconds or HTTP-date) for 429/503.
- Default `--retries 10` for downloads, `3` for extraction requests. Flag `--retries N|infinite`.
- Idempotent methods only (GET/HEAD) unless the caller passes `WithRetryPost()`.

### 8.4 Rate limiting
- Per-host token bucket. Defaults: none. Flags: `--limit-rate 2M` (bandwidth, bytes/s, applied in the downloader), `--sleep-requests 1.5` (seconds between extractor HTTP calls), `--sleep-interval 5 --max-sleep-interval 15` (random delay between downloads).

### 8.5 Debug
`--debug-http` logs method, URL, status, elapsed, and redacted headers (`Authorization`, `Cookie`, `Set-Cookie` values replaced by `***`). `--dump-pages` writes every response body to `./dump/<n>-<host>.html` (used to create fixtures).

---

## 9. Cookies, login and authentication

### 9.1 Cookie sources (priority high → low)
1. `--cookies FILE` — Netscape format (`# Netscape HTTP Cookie File`, 7 tab-separated fields). Parse manually (handle `#HttpOnly_` prefix).
2. `--cookies-from-browser BROWSER[:PROFILE]` — chrome, chromium, edge, firefox, brave, safari, opera. Use `kooky`. On failure print an actionable message (browser running/locked DB, keychain permission).
3. In-session cookies from responses (jar).
4. `--cookies-save FILE` writes the jar back at exit (Netscape format).

### 9.2 Login
- `-u/--username`, `-p/--password` (or `--netrc` using `~/.netrc` / `_netrc`), `--password-from-stdin`.
- Each extractor may implement an optional `Login(ctx, deps, user, pass) error`. If a site needs login and no credentials/cookies are provided → `ErrLoginRequired` with a hint listing the exact flags to use.
- `--video-password` for password-protected videos (Vimeo-style).
- `--add-header "Authorization: Bearer ..."` for token-based sites.
- Never log passwords; mask in `--verbose`.

### 9.3 Age gate / geo
- `--age-limit N` skip videos above age limit.
- `--geo-bypass-country CC` adds `X-Forwarded-For` with a random IP from that country's range *(optional; low reliability — document it)*.

---

## 10. Downloader engine

### 10.1 Interface

```go
// internal/download/downloader.go
type Downloader interface {
    // Download fetches f into dst (a path WITHOUT .part). Returns final size.
    Download(ctx context.Context, f *core.Format, dst string, ev EventSink) (int64, error)
}

type EventSink interface {
    Start(total int64, label string)       // total=-1 unknown
    Progress(done int64, speedBps float64, eta time.Duration)
    Finish(err error)
}

func For(p core.Protocol) Downloader
```

### 10.2 HTTP downloader (`http.go`)
Algorithm for a single-URL format:

1. **Probe**: `HEAD` (fallback to `GET` with `Range: bytes=0-0`) to get `Content-Length`, `Accept-Ranges`, `ETag`, `Last-Modified`, final URL after redirects, and `Content-Disposition` filename.
2. **Resume**: if `<dst>.part` exists and server supports ranges → send `Range: bytes=<size>-` with `If-Range: <ETag|Last-Modified>`. If server replies `200` instead of `206`, truncate and restart. If `416` and size == Content-Length → treat as complete.
3. **Chunked parallel mode** *(enabled when `Accept-Ranges: bytes`, size ≥ 10 MiB, and `--concurrent-chunks N` > 1; default 1 for safety since some CDNs throttle by connection)*: split into chunks of `--chunk-size` (default 10 MiB); N workers each write to their offset via `WriteAt` on a preallocated file. A sidecar `<dst>.part.state` (JSON: url, size, etag, chunk completion bitmap) allows resume.
4. **Write**: stream with a 256 KiB buffer; `fsync` every 64 MiB and at the end.
5. **Throughput limit**: wrap reader in a token-bucket reader if `--limit-rate`.
6. **Stall detection**: if no bytes for `--read-timeout` (default 30 s) → cancel and retry.
7. **Integrity**: if `Content-Length` known and final size mismatches → retry/resume; if still mismatching after retries → `ErrIncomplete`.
8. **Finish**: atomically `os.Rename(dst.part, dst)`; remove `.state`.
9. **Disk space** check before start when size is known (`syscall.Statfs` / `golang.org/x/sys`): require `size * 1.1` free (merged output needs space too; the pipeline computes the sum).

### 10.3 Segmented downloader (`segments.go`) shared by HLS/DASH
```go
type SegmentJob struct {
    Index int
    URL   string
    Range *core.ByteRange
    Dec   Decryptor // may be nil
}

func RunSegments(ctx, jobs []SegmentJob, workers int, out io.WriteSeeker-or-ordered-writer, ev EventSink) error
```
- Worker pool of `--concurrent-fragments N` (default 4).
- Each segment downloaded to memory (segments are small) or to `<tmp>/<idx>.seg` when > 8 MiB.
- An **ordered writer** appends segments to the output in index order (buffer out-of-order completions in a map; cap memory by limiting in-flight window to `workers*2`).
- Per-segment retry (default 5) with backoff; `--skip-unavailable-fragments` continues past 404 segments (warn).
- Resume: sidecar `<dst>.part.state` records the highest contiguous completed index.
- Progress total = number of segments (approximate bytes via average).

### 10.4 Temp files and cleanup
- Work dir: `--paths temp:DIR` (default: next to the output file, named `.mdl-<id>/`).
- On success: delete temps (unless `--keep-temp`). On failure/Ctrl-C: keep `.part` files for resume, delete nothing else.
- Handle SIGINT/SIGTERM: cancel context, flush state, exit code 130.

### 10.5 Multiple selected formats
When the selection is `video+audio`, download both **concurrently** (2 goroutines), each with its own progress bar, then call the muxer.

---

## 11. HLS support

Package `internal/manifest/m3u8` + `internal/download/hls.go`.

### 11.1 Parser requirements
Parse per RFC 8216. Support tags:
`#EXTM3U`, `#EXT-X-VERSION`, `#EXT-X-STREAM-INF` (BANDWIDTH, AVERAGE-BANDWIDTH, RESOLUTION, CODECS, FRAME-RATE, AUDIO, SUBTITLES), `#EXT-X-MEDIA` (TYPE=AUDIO|SUBTITLES|VIDEO, GROUP-ID, NAME, LANGUAGE, URI, DEFAULT, AUTOSELECT), `#EXT-X-I-FRAME-STREAM-INF` (ignore), `#EXTINF`, `#EXT-X-TARGETDURATION`, `#EXT-X-MEDIA-SEQUENCE`, `#EXT-X-KEY` (METHOD=NONE|AES-128|SAMPLE-AES, URI, IV), `#EXT-X-MAP` (init segment, BYTERANGE), `#EXT-X-BYTERANGE`, `#EXT-X-DISCONTINUITY`, `#EXT-X-ENDLIST`, `#EXT-X-PLAYLIST-TYPE`.

Relative URIs resolve against the playlist URL. Handle `\r\n`, BOM, quoted attributes with commas.

### 11.2 Master → Formats
For each `STREAM-INF` produce one `Format{Protocol: hls, URL: variantURL, Height, Width, TBitrate=BANDWIDTH/1000, VCodec/ACodec from CODECS, Ext:"mp4"}`. If `AUDIO=<group>` references separate audio renditions, emit those as separate `audio` formats and mark the video variant `video` only (so the selector can merge them).

### 11.3 Media playlist download
1. Fetch playlist; build `[]SegmentJob`. If `#EXT-X-MAP` → first job is the init segment.
2. Decryption: `AES-128` → fetch key once (cache), decrypt each segment with AES-CBC, PKCS7 unpad; IV = explicit IV or 16-byte big-endian media sequence number. `SAMPLE-AES` or other methods → `ErrDRM` ("unsupported encryption").
3. Output container: write raw concatenated segments to `.ts` or `.mp4` (fMP4 if MAP present), then remux through ffmpeg (`-c copy`) to fix timestamps (`-bsf:a aac_adtstoasc` for ADTS AAC into MP4).
4. VOD vs live: if no `ENDLIST` → live. v1: by default refuse with a clear message unless `--live-from-start`/`--record-live` given *(optional feature; if implemented, re-poll playlist every `targetduration/2`)*.
5. Discontinuities: if codecs change mid-stream, split outputs *(optional)*; otherwise rely on ffmpeg concat.

---

## 12. DASH support

Package `internal/manifest/mpd` + `internal/download/dash.go`.

### 12.1 Parser requirements
Parse `MPD` → `Period` → `AdaptationSet` → `Representation`. Support:
- `SegmentTemplate` with `$Number$`, `$Time$`, `$RepresentationID$`, `$Bandwidth$` and `%0Nd` padding; `SegmentTimeline` (`S@t`, `@d`, `@r`).
- `SegmentList`, `SegmentBase` (+ `indexRange`, sidx byte-range indexing), and single-URL `BaseURL` representations.
- `BaseURL` inheritance at MPD/Period/AdaptationSet/Representation levels.
- `@mimeType`, `@codecs`, `@bandwidth`, `@width`, `@height`, `@frameRate`, `@audioSamplingRate`, `@lang`.
- `ContentProtection` present → inspect scheme: `urn:mpeg:dash:mp4protection:2011` (CENC) or any Widevine/PlayReady UUID → `ErrDRM`.
- Multiple periods: concatenate in order (v1: support only if codecs identical; otherwise error with message).
- Durations in ISO-8601 (`PT1H2M3.5S`).

### 12.2 Output
Each `Representation` → one `Format` (`video` or `audio` type by mimeType/contentType), with a pre-resolved `Segments` list (init segment first). Downloader uses `RunSegments`; output is fMP4 which the muxer merges video+audio with `-c copy`.

---

## 13. Format selection

Package `internal/selector`. Flag: `-f/--format EXPR` (default `bv*+ba/b`).

### 13.1 Grammar (EBNF)

```
expr       = alt { "/" alt } ;                  # fallback alternatives, left to right
alt        = merge { "," merge } ;              # ',' = download multiple independent selections
merge      = term { "+" term } ;                # '+' = merge streams (video+audio)
term       = selector [ filters ] | "(" expr ")" ;
selector   = "best" | "worst" | "b" | "w"
           | "bv" | "wv" | "bv*" | "wv*"       # video-only / any-video
           | "ba" | "wa" | "ba*" | "wa*"       # audio-only / any-audio
           | format_id ;                        # exact id
filters    = { "[" field op value "]" } ;
field      = "height" | "width" | "fps" | "tbr" | "vbr" | "abr" | "asr" | "filesize"
           | "ext" | "vcodec" | "acodec" | "protocol" | "format_id" | "format_note" | "language" ;
op         = "<" | "<=" | ">" | ">=" | "=" | "!=" | "*=" | "^=" | "$=" | "~=" ;
                                               # *=contains ^=startswith $=endswith ~=regex
                                               # prefix "!" before op negates string ops: [ext!=mp4]
value      = number [ unit ] | string ;         # units: K, M, G (filesize), no spaces
```

Meanings of the selectors:
- `b`/`best`: best **muxed** (video+audio) format; `bv`: best video-only; `ba`: best audio-only.
- `bv*`: best format that has video (muxed or video-only); `ba*`: best that has audio.
- `w*` variants pick the worst.
- Missing numeric field with a comparison filter → format excluded, except `[field?<=N]` (trailing `?` after field) keeps it.

### 13.2 Examples (must be in unit tests)
| Expression | Result |
|---|---|
| `best` | best muxed |
| `bv*+ba/b` | best video + best audio merged; if audio-only or video-only missing, fall back to best muxed |
| `bv[height<=720]+ba` | ≤720p video + best audio |
| `ba` | audio only |
| `b[ext=mp4]/b` | best mp4 muxed, else best any |
| `137+140` | exact IDs |
| `bv[vcodec^=avc1]+ba[acodec^=mp4a]` | H.264 + AAC for compatibility |
| `bv*[filesize<500M]+ba` | size limit |
| `(bv+ba)/b,ba` | two separate outputs: first merged video, plus an audio-only file |

### 13.3 Quality ranking (`sort.go`)
Default sort key (descending priority): `preference` → `has_video` → `height` → `fps` → `vcodec_rank` (av1 > vp9 > h265 > h264 > others, **user-configurable** via `-S`) → `tbr` → `acodec_rank` (opus > aac > mp3) → `abr` → `ext_rank` → `format_id`.
Flag `-S "res:1080,+size,ext"` overrides (document syntax in `docs/FORMAT_SELECTION.md`; v1 may implement only `res`, `fps`, `size`, `br`, `vcodec`, `acodec`, `ext` keys with optional `+`/`-` prefix and `:value` cap).

### 13.4 Output of selector
```go
type Selection struct {
    Groups [][]core.Format // each group: 1 format (download as-is) or 2+ (merge)
}
```
`ErrNoFormats` if nothing matched — error message prints available formats count and suggests `-F`.

### 13.5 `-F/--list-formats` table
```
ID      EXT   RES        FPS  TBR   PROTO  VCODEC       ACODEC      SIZE      NOTE
137     mp4   1920x1080  30   4500  https  avc1.640028  video only  ~210MiB   1080p
140     m4a   audio only -    128   https  none         mp4a.40.2   ~8.1MiB   medium
hls-720 mp4   1280x720   30   2500  m3u8   avc1.4d401f  mp4a.40.2   ~95MiB    720p
```
Sorted ascending by quality (worst at top, best at bottom). Use a tabwriter. With `--json`, print the full `MediaInfo` instead.

---

## 14. Output naming templates

Flag: `-o/--output TEMPLATE`, default `%(title)s [%(id)s].%(ext)s`.

### 14.1 Syntax
`%(field)s`, with optional formatting: `%(field)05d` (numeric), `%(field).50s` (truncate), `%(field|default)s` (fallback if empty), `%(upload_date>%Y-%m-%d)s` (date reformat), `%%` literal percent. Nested paths: `%(uploader)s/%(playlist)s/%(title)s.%(ext)s` (directories created automatically).

### 14.2 Available fields
`id, title, ext, uploader, uploader_id, upload_date, duration, duration_string, width, height, fps, format_id, vcodec, acodec, extractor, webpage_url, playlist, playlist_id, playlist_index, n_entries, epoch (unix time of download)`. Also any key in `MediaInfo.Extra` as `%(extra.key)s`.

### 14.3 Sanitization (`template.SanitizeFilename`)
- Replace path separators in **field values** (`/ \`) with `⧸` or `_`; template literal separators stay.
- Windows-invalid chars `<>:"|?*` → full-width equivalents or `_`; strip control chars; trim trailing dots/spaces.
- Reserved Windows names (`CON`, `PRN`, `NUL`, `COM1`…) get a `_` prefix.
- `--restrict-filenames` → ASCII-only, spaces→`_`; `--windows-filenames` forces Windows rules on any OS.
- Max component length 200 bytes (UTF-8-safe truncation, preserve extension); `--trim-filenames N`.
- Collision: if file exists and `--no-overwrites` (default) → skip with message "already downloaded"; `--force-overwrites` replaces; `--auto-number` appends ` (1)`, ` (2)`.

### 14.4 Paths
`-P/--paths [TYPES:]PATH` — types: `home` (final dir), `temp`. Example: `-P home:~/Videos -P temp:/tmp/mdl`.

---

## 15. Muxer / post-processing (ffmpeg)

Package `internal/mux`.

### 15.1 Discovery
Order: `--ffmpeg-location PATH` → `./ffmpeg(.exe)` next to the binary → `$PATH`. Run `ffmpeg -version` once, cache result and parse version. If missing and merge is needed → fail with: *"ffmpeg is required to merge separate video and audio streams. Install it or use a muxed format: -f b"*. If missing and no merge needed → continue (HLS output stays `.ts`; warn).

### 15.2 Operations
| Operation | Command pattern |
|---|---|
| Merge A+V | `ffmpeg -hide_banner -loglevel error -i v -i a -map 0:v:0 -map 1:a:0 -c copy [-movflags +faststart] out.mp4` |
| Remux TS→MP4 | `ffmpeg -i in.ts -c copy -bsf:a aac_adtstoasc out.mp4` |
| Extract audio | `-x --audio-format mp3|m4a|opus|flac|wav --audio-quality 0..10` → `ffmpeg -i in -vn -c:a libmp3lame -q:a 2 out.mp3` (use `-c copy` when codec already matches) |
| Embed thumbnail | mp4/m4a: `-i img -map 0 -map 1 -c copy -disposition:v:1 attached_pic`; mp3: id3 `APIC`; mkv: attachment |
| Embed subtitles | mp4: `-c:s mov_text`; mkv/webm: `-c:s copy`/`webvtt` |
| Embed metadata | `-metadata title=… -metadata artist=… -metadata date=… -metadata comment=…` (+ chapters file via ffmetadata) |
| Re-encode (rare) | `--recode-video FMT` → `-c:v libx264 -c:a aac` (document: slow) |

### 15.3 Container choice for merge
Default `--merge-output-format`: `mp4` if video codec ∈ {h264, h265, av1} and audio ∈ {aac, mp3, opus-in-mp4-ok}; else `mkv`. `webm` only if vp9/av1 + opus/vorbis. Flag overrides.

### 15.4 Safety
- Build argv as a slice; **never** use `sh -c` with interpolated strings.
- Output to `<final>.tmp.<ext>`, rename on success, delete inputs unless `-k/--keep-video`.
- Capture stderr; on failure show last 20 lines at `--verbose`, a short message otherwise.
- Set `-nostdin`. Respect ctx cancel (kill process group).

---

## 16. Subtitles, thumbnails, metadata

- `--write-subs`, `--write-auto-subs`, `--sub-langs en,fr,all`, `--sub-format vtt/best`, `--embed-subs`.
- Download subtitle files via the HTTP downloader; convert VTT↔SRT in pure Go (simple parser) when `--convert-subs srt` requested; for ASS/other use ffmpeg.
- `--write-thumbnail` (best/last in list), `--embed-thumbnail`, `--convert-thumbnails jpg|png` via ffmpeg.
- `--write-info-json` writes the `MediaInfo` JSON next to the media (`<name>.info.json`).
- `--write-description` writes `<name>.description`.
- `--embed-metadata` / `--embed-chapters` as in §15.
- Filenames for sidecars derive from the media output template with the extension replaced (`.en.vtt`, `.jpg`, `.info.json`).

---

## 17. CLI specification

Binary: `mdl`. Default action (no subcommand) = download.

### 17.1 Commands
| Command | Purpose |
|---|---|
| `mdl [flags] URL...` | download (default) |
| `mdl extractors` | list supported sites (`--json` available) |
| `mdl extractor-info NAME` | show supported URL patterns, login requirement, notes |
| `mdl update` | self-update from GitHub releases (checksum verify) |
| `mdl version` | version, commit, build date, Go version, ffmpeg status |
| `mdl completion bash|zsh|fish|powershell` | shell completions (cobra built-in) |
| `mdl config path|show|init` | print path, effective config, write a starter file |

### 17.2 Flags (grouped)

**General**
`-h/--help`, `--version`, `-v/--verbose`, `-q/--quiet`, `--no-warnings`, `--no-color`, `--ignore-errors` (`-i`, continue on error in batches), `--abort-on-error`, `--config-file PATH`, `--no-config`, `--no-interactive` (never prompt), `--no-update-check`.

**Input**
`-a/--batch-file FILE` (`-` = stdin; ignore blank lines and lines starting `#`/`;`), `--playlist-items 1-3,7,-1`, `--playlist-start N`, `--playlist-end N`, `--max-downloads N`, `--no-playlist` (if URL is a video inside a playlist), `--yes-playlist`, `--break-on-existing`, `--match-title REGEX`, `--reject-title REGEX`, `--min-duration S`, `--max-duration S`, `--date YYYYMMDD`, `--datebefore`, `--dateafter`.

**Network**
`--proxy URL`, `--socket-timeout S` (default 30), `--source-address IP`, `-4/--force-ipv4`, `-6/--force-ipv6`, `--no-check-certificate`, `--user-agent UA`, `--referer URL`, `--add-header "K: V"`, `--retries N|infinite`, `--fragment-retries N`, `--sleep-requests S`, `--sleep-interval S`, `--max-sleep-interval S`.

**Auth**
`-u/--username`, `-p/--password`, `--netrc`, `--video-password`, `--cookies FILE`, `--cookies-from-browser BROWSER[:PROFILE]`, `--cookies-save FILE`.

**Format**
`-f/--format EXPR`, `-S/--format-sort KEYS`, `-F/--list-formats`, `--merge-output-format EXT`, `--prefer-free-formats`, `--allow-unplayable-formats` (never implemented; reject with message), `--check-formats` (HEAD each candidate URL before choosing).

**Download**
`-r/--limit-rate RATE` (e.g. `500K`, `2M`), `--concurrent-fragments N`, `--concurrent-chunks N`, `--chunk-size SIZE`, `--read-timeout S`, `--no-continue`, `--no-part` (write directly to final name), `--skip-unavailable-fragments`, `--keep-fragments`, `--live-from-start` *(optional)*.

**Output / Filesystem**
`-o/--output TMPL`, `-P/--paths`, `--restrict-filenames`, `--windows-filenames`, `--trim-filenames N`, `--no-overwrites` (default), `--force-overwrites`, `--auto-number`, `--no-mtime` (default sets file mtime to upload date), `--download-archive FILE`, `--no-download-archive`.

**Metadata / extras**
`--write-subs`, `--write-auto-subs`, `--sub-langs`, `--sub-format`, `--convert-subs`, `--embed-subs`, `--write-thumbnail`, `--embed-thumbnail`, `--convert-thumbnails`, `--write-info-json`, `--write-description`, `--embed-metadata`, `--embed-chapters`.

**Post-processing**
`-x/--extract-audio`, `--audio-format`, `--audio-quality`, `--recode-video FMT`, `-k/--keep-video`, `--ffmpeg-location PATH`, `--exec CMD` (run after each file; `{}` = path; executed with argv split, **not** a shell, unless `--exec-shell`).

**Simulation / info**
`-s/--simulate` (do everything except download), `--skip-download`, `--print TMPL` (print template per video, then exit unless combined), `-g/--get-url`, `-e/--get-title`, `--get-id`, `--get-filename`, `-j/--json` (single JSON object per video, one line each = JSON Lines), `-J/--dump-single-json`, `--dump-pages`, `--debug-http`, `--progress-template`, `--newline` (progress on new lines, for logs), `--console-title`.

### 17.3 Precedence of settings
1. CLI flags
2. Environment (`MDL_<FLAGNAME>` upper-snake, e.g. `MDL_PROXY`)
3. Config file (project `./mdl.toml`, then user config path §18)
4. Built-in defaults

### 17.4 Interactive behavior
- If stdout is a TTY and not `--no-interactive` → progress bars.
- If `-F` and multiple matched formats → no prompts ever (v1 does not ask questions). Prompts only for missing password when `--username` given without `--password` (read with echo off).
- Non-TTY: print one line per 5 s progress or none with `--quiet`.

### 17.5 Example sessions
```console
$ mdl https://example.com/video/123
[example] 123: Downloading webpage
[info] 123: format 1080p (avc1+mp4a) -> merging
[download] 100% of 210.55MiB in 00:00:42 at 5.01MiB/s
[merge] Merging formats into "My Video [123].mp4"

$ mdl -F https://example.com/video/123
$ mdl -f "bv[height<=720]+ba" -o "%(uploader)s/%(title)s.%(ext)s" URL
$ mdl -x --audio-format mp3 --embed-thumbnail URL
$ mdl -a list.txt --download-archive done.txt --sleep-interval 3
$ mdl --cookies-from-browser firefox https://facebook.com/watch/?v=...
$ mdl -J URL | jq '.formats[] | {format_id,height}'
```

---

## 18. Configuration file

Format: **TOML**. Search order (first found wins, later ones merged underneath):
1. `--config-file PATH`
2. `./mdl.toml`
3. Linux/macOS: `$XDG_CONFIG_HOME/mdl/config.toml` (fallback `~/.config/mdl/config.toml`); macOS also `~/Library/Application Support/mdl/config.toml`; Windows: `%APPDATA%\mdl\config.toml`.

Keys mirror long flag names with dashes → underscores:

```toml
# ~/.config/mdl/config.toml
format = "bv*[height<=1080]+ba/b"
output = "%(uploader)s/%(title)s [%(id)s].%(ext)s"
merge_output_format = "mkv"
download_archive = "~/.local/share/mdl/archive.txt"
retries = 10
concurrent_fragments = 6
embed_metadata = true
embed_thumbnail = true
cookies_from_browser = "firefox"
add_header = ["Accept-Language: en-US,en;q=0.9"]

[paths]
home = "~/Videos/mdl"
temp = "/tmp/mdl"

# per-extractor overrides
[extractor.youtube]
format = "bv*[height<=720]+ba"

[extractor.facebook]
cookies = "~/fb-cookies.txt"
```

Rules: unknown keys → warning (not error). `~` and `$ENV` expanded. `mdl config init` writes this file with comments. Per-extractor sections are merged over global ones when that extractor handles the URL.

---

## 19. Download archive

Purpose: skip items already downloaded (essential for channel/playlist cron jobs).

- File: plain text, one entry per line: `<extractor> <id>` (e.g., `youtube dQw4w9WgXcQ`).
- Load into a `map[string]struct{}` at start. Append (with `O_APPEND`, single `write`, flush) **after** a file is fully finished and post-processed. Use a file lock (`flock` / `LockFileEx`) to allow concurrent processes.
- Before extraction (when the ID is known from the URL) and after extraction, check membership → print `[download] X has already been recorded in the archive` and skip.
- `--break-on-existing` stops the whole run at the first archived item (useful for newest-first channel feeds).

---

## 20. Progress UI and logging

### 20.1 Logging (`internal/ui/logger.go`)
- Levels: `error`, `warn`, `info` (default), `debug` (`-v`), `trace` (`--debug-http`).
- Prefix tags in info output: `[extractor-name]`, `[info]`, `[download]`, `[merge]`, `[archive]`, `[warning]`, `[error]`.
- Logs and messages → **stderr**; data output (`--print`, `-j`, `-g`, `-F` table) → **stdout**. This keeps pipes clean.
- Color on TTY unless `--no-color` or `NO_COLOR` env set.

### 20.2 Progress bars (`mpb`)
```
[download] My Video.f137.mp4  47.3% of ~210.55MiB at 5.01MiB/s ETA 00:21
```
- Fields: percent, total (prefix `~` if approximate), speed (EMA over 5 s), ETA, fragment `N/M` for segmented.
- One bar per concurrent format. Final line on completion shows total time and average speed.
- `--newline` or non-TTY: plain lines every 5 s.
- `--progress-template` *(optional)*: Go text/template with `{{.Percent}} {{.Speed}} ...`.

---

## 21. Error handling and exit codes

### 21.1 Typed errors (`core/errors.go`)
```go
var (
    ErrUnsupportedURL = errors.New("unsupported URL")
    ErrNotFound       = errors.New("video not found or removed")
    ErrLoginRequired  = errors.New("login required")
    ErrGeoBlocked     = errors.New("content not available in your region")
    ErrDRM            = errors.New("content is DRM-protected; not supported")
    ErrRateLimited    = errors.New("rate limited by the site")
    ErrLive           = errors.New("live stream not supported without --live-from-start")
    ErrNoFormats      = errors.New("no format matches the selection")
    ErrIncomplete     = errors.New("download incomplete")
    ErrFFmpeg         = errors.New("ffmpeg error")
    ErrExtractor      = errors.New("extractor failed (site may have changed)")
    ErrInterrupted    = errors.New("interrupted")
)

// ExtractorError wraps with context; use errors.Is for the sentinels above.
type ExtractorError struct {
    Extractor string
    URL       string
    Err       error
    Hint      string   // user-facing suggestion
    Expected  bool     // true: user/site condition; false: probable bug
}
```
For `Expected == false` print: *"Extractor 'X' failed. The site may have changed. Run with -v and report this at <issues URL>."*

### 21.2 Exit codes
| Code | Meaning |
|---|---|
| 0 | all requested items succeeded (or skipped by archive) |
| 1 | generic/unknown error |
| 2 | CLI usage error (bad flags, bad `-f` syntax) |
| 3 | at least one item failed (with `--ignore-errors`) |
| 4 | unsupported URL |
| 5 | network error after retries |
| 6 | login required / auth failed |
| 7 | content unavailable (not found, geo-blocked, DRM) |
| 8 | ffmpeg missing or failed |
| 9 | filesystem error (permissions, disk full) |
| 130 | interrupted by user (SIGINT) |

With multiple URLs, exit code = highest-severity failure, or `3` when `--ignore-errors` masked failures.

### 21.3 Panics
Each extractor call is wrapped in `defer recover()`; a panic becomes `ExtractorError{Expected:false}` with a stack trace shown only under `-v`. A buggy extractor must never crash the batch.

---

## 22. Concurrency model

- Top-level: URLs processed **sequentially** by default (predictable output/rate limits). `--parallel-urls N` *(optional)* runs N pipelines concurrently, each with its own progress bar.
- Inside a pipeline: video+audio concurrent; segments by worker pool.
- All goroutines take a `context.Context`; one root context cancelled by signal handling (`signal.NotifyContext`).
- Use `errgroup.Group` (`golang.org/x/sync/errgroup`) for fan-out; first error cancels siblings.
- Shared mutable state (archive, cookie jar, rate limiter) protected by mutexes; run tests with `-race`.

---

## 23. Testing strategy

### 23.1 Levels
| Level | What | How |
|---|---|---|
| Unit | selector parser/eval, template engine, sanitizer, m3u8/mpd parsers, size/duration helpers, retry/backoff math | table-driven tests |
| Extractor | each site's `Extract` | fake HTTP client serving fixtures; compare to golden JSON |
| Downloader | resume, range, chunking, stall, segments ordering, AES-128 | `httptest.Server` with scripted behavior (drops, 206/200/416, slow bodies) |
| Integration | CLI end-to-end with local test server + real ffmpeg (skipped if missing) | `go test -tags=integration` |
| Live (manual) | real sites | `go test -tags=live ./internal/extractors/... -run Live` — never in CI default |

### 23.2 Fixture workflow
1. `mdl --dump-pages URL` saves raw responses.
2. Copy relevant files to `testdata/fixtures/<site>/<case>/NN-name.html|json`.
3. A tiny `fakeHTTP` maps `METHOD URL → fixture file` via `testdata/fixtures/<site>/<case>/routes.json`:
   ```json
   [{"method":"GET","url":"https://example.com/video/123","file":"01-page.html","status":200}]
   ```
4. Test asserts `Extract()` output equals `testdata/golden/<site>/<case>.json`; `go test -update` regenerates golden files (review diff in PR).
5. **Scrub** secrets/tokens/cookies from fixtures before commit.

### 23.3 Required test cases per extractor
- Happy path (muxed), happy path (separate A/V) if applicable.
- Removed/private video → `ErrNotFound`/`ErrLoginRequired`.
- Geo block → `ErrGeoBlocked`.
- Playlist (if supported).
- Malformed/empty page → `ErrExtractor`, never a panic.

### 23.4 CI (GitHub Actions)
`go vet`, `golangci-lint`, `go test -race ./...`, build matrix (linux/mac/windows × amd64/arm64) with `CGO_ENABLED=0`, coverage report; scheduled nightly **live smoke test** job that is allowed to fail and opens an issue listing broken extractors.

---

## 24. Security considerations

- **No shell injection**: ffmpeg and `--exec` run with argv arrays (see §15.4, §17.2).
- **Path traversal**: sanitize every template field; after building the final path, verify `filepath.Clean(path)` is inside the target home dir (reject `..`).
- **Cookie secrets**: file perms `0600` when writing cookies; redact in logs.
- **TLS**: verify by default; warn loudly when disabled.
- **Untrusted manifests/JS**: JS evaluation (goja) is sandboxed—no `require`, no network, execution time limit (e.g., 5 s) and memory cap via interrupt.
- **Zip-bomb-like responses**: cap non-media response bodies at 64 MiB (`io.LimitReader`).
- **Self-update**: download over HTTPS, verify SHA-256 (and signature when available) before replacing the binary; atomic replace.
- **SSRF-like behavior**: not a server, but refuse `file://` and other non-http(s) schemes from untrusted manifests.
- Don't store credentials in config by default; `--netrc` or password prompt preferred.

---

## 25. Build, release and self-update

**Makefile targets:** `make build`, `make test`, `make lint`, `make cover`, `make release-snapshot`, `make new-extractor NAME=site`.

**Version injection:** `-ldflags "-s -w -X main.version=$(git describe --tags) -X main.commit=$(git rev-parse --short HEAD) -X main.date=$(date -u +%FT%TZ)"`.

**GoReleaser:** builds for `linux/{amd64,arm64,arm}`, `darwin/{amd64,arm64}`, `windows/{amd64,arm64}`; archives `tar.gz` (zip on Windows); `checksums.txt`; Homebrew tap and Scoop manifest *(optional)*.

**Self-update (`mdl update`)**
1. `GET https://api.github.com/repos/<owner>/mdl/releases/latest`.
2. Pick asset for `GOOS/GOARCH`; download; verify against `checksums.txt`.
3. Write to `<exe>.new`, `chmod +x`, rename over the running executable (on Windows: rename current to `.old` first, delete at next start).
4. `--channel stable|nightly`.
Because extractors rot quickly, print a hint when the binary is older than 60 days: *"This version is N days old; run `mdl update`."* (once per day, cached in the state dir, disabled by `--no-update-check`).

---

## 26. Implementation phases and milestones

Each milestone has a **demo command** and **exit criteria** so progress is verifiable.

### M0 — Skeleton (1–2 days)
- Go module, cobra root, flags struct, `core/types.go`, `core/errors.go`, logger, version command, CI pipeline.
- **Exit:** `mdl version` works; CI green on 3 OSes.

### M1 — HTTP client + direct downloader (2–4 days)
- `httpx` with retry, headers, proxy, cookies (Netscape file).
- HTTP downloader with resume + progress bar + `.part` handling.
- `direct` extractor; template engine; filename sanitizer.
- **Exit:** `mdl http://localhost:8080/file.mp4` downloads, survives `kill -9` mid-way and resumes; tests with `httptest`.

### M2 — Registry, Router, generic HTML extractor, first real site (3–5 days)
- Extractor interface + registry + helpers + fixture test harness.
- `generic_html` extractor and one easy real site (one that exposes plain MP4 links).
- `mdl extractors`, `scripts/new_extractor.sh`.
- **Exit:** a new junior dev can add a toy site in <1 hour following `docs/WRITING_EXTRACTORS.md`.

### M3 — Format selector (3–4 days)
- Parser, evaluator, sorter, `-F` table, `-S`.
- **Exit:** all tests in §13.2 pass; fuzz test for the parser (no panics).

### M4 — HLS + ffmpeg muxer (4–6 days)
- m3u8 parser, segment worker pool, AES-128, ordered writer, resume.
- ffmpeg discovery, remux, merge A+V.
- **Exit:** download a public VOD HLS stream and a separate-A/V pair into a playable MP4.

### M5 — DASH (3–5 days)
- MPD parser (Template/Timeline/List/Base), fMP4 download, merge.
- **Exit:** public DASH sample (e.g., standard test streams) plays after download.

### M6 — Metadata features (2–3 days)
- Subtitles, thumbnails, info-json, embed metadata/thumbnail/subs, `-x` audio extraction.

### M7 — Batch, playlists, archive, config (3–4 days)
- `-a`, playlist items/filters, archive file with locking, TOML config + env precedence, `--exec`, exit codes finalized.

### M8 — Facebook extractor (4–8 days, ongoing)
- See §28.2. Cookie support is a prerequisite (M1).

### M9 — YouTube extractor (1–3 weeks, ongoing maintenance)
- See §28.3. JS signature solving via goja.

### M10 — Polish & release (3–5 days)
- Docs, README with legal notice, shell completions, goreleaser, self-update, nightly live-smoke CI.

---

## 27. Guide: writing a new extractor (copy into `docs/WRITING_EXTRACTORS.md`)

### 27.1 Steps
1. `make new-extractor NAME=mysite` → creates `internal/extractors/mysite.go` and `internal/extractors/mysite_test.go` + fixture folder.
2. Open the site in a browser; DevTools → Network. Find where the media URL appears: (a) in the HTML (`<video src>`, `og:video`, JSON-LD), (b) in an inline JSON blob (`window.__DATA__ = {...}`), or (c) from an API/XHR call returning JSON. Prefer (c) then (b) then (a).
3. Save the responses with `--dump-pages` for fixtures.
4. Implement `Match` with an anchored regex on host + path; capture the video ID with a named group.
5. Implement `Extract`: fetch → parse → build `MediaInfo` → return.
6. Run the tests; generate golden with `go test -update`.
7. Run live: `mdl -F https://mysite/...` then actually download.
8. Open a PR with: extractor file, fixtures, golden, one line in `CHANGELOG.md`.

### 27.2 Template (scaffold output)
```go
package extractors

import (
    "context"
    "net/url"
    "regexp"

    "mdl/internal/core"
    "mdl/internal/extractor"
)

var mysiteRe = regexp.MustCompile(`^https?://(?:www\.)?mysite\.com/watch/(?P<id>[A-Za-z0-9_-]+)`)

type mysite struct{}

func init() { extractor.Register(&mysite{}) }

func (*mysite) Name() string { return "mysite" }

func (*mysite) Match(u *url.URL) bool { return mysiteRe.MatchString(u.String()) }

func (e *mysite) Extract(ctx context.Context, raw string, d *extractor.Deps) (*core.Result, error) {
    m := mysiteRe.FindStringSubmatch(raw)
    id := m[mysiteRe.SubexpIndex("id")]

    // 1. fetch the API/page
    var data struct {
        Title string `json:"title"`
        Sources []struct {
            URL    string `json:"url"`
            Height int    `json:"height"`
            Type   string `json:"type"` // "mp4" | "hls"
        } `json:"sources"`
    }
    if err := d.HTTP.GetJSON(ctx, "https://mysite.com/api/video/"+id, &data); err != nil {
        return nil, &core.ExtractorError{Extractor: "mysite", URL: raw, Err: err}
    }

    // 2. build formats
    info := &core.MediaInfo{ID: id, Extractor: "mysite", WebpageURL: raw, Title: data.Title}
    for _, s := range data.Sources {
        f := core.Format{ID: s.Type + "-" + itoa(s.Height), URL: s.URL, Height: s.Height,
            Type: core.MediaVideoAudio, Ext: "mp4", Protocol: core.ProtoHTTPS,
            Headers: map[string]string{"Referer": raw}}
        if s.Type == "hls" { f.Protocol = core.ProtoHLS }
        info.Formats = append(info.Formats, f)
    }
    return &core.Result{Single: info}, nil
}
```

### 27.3 Common pitfalls (list in docs)
- CDN returns 403 without `Referer` → set `Format.Headers`.
- Signed URLs expire in minutes → do not cache `MediaInfo` on disk for long; the pipeline re-extracts if a download gets 403/410 mid-way (retry hook `Extractor.Refresh`, optional).
- JSON embedded in HTML contains escaped slashes (`\/`) and unicode escapes → use `UnescapeJSONString`.
- Never regex-parse nested JSON: scan balanced braces and `gjson`.
- Don't hardcode API keys that rotate; read them from the page/JS if possible and add a fallback.
- Respect pagination for playlists; yield `Entry` URLs lazily.

---

## 28. Site notes

### 28.1 Direct files and generic HTML
- `direct`: build one `Format` from the URL; `ext` from path/`Content-Type`; title from filename; `ID` = SHA1(url)[:12].
- `generic_html` search order: JSON-LD `VideoObject.contentUrl`, `og:video:url|secure_url`, `twitter:player:stream`, `<video src>`/`<source src type>`, `<meta itemprop=contentUrl>`, regexes for `https?://[^"'\s]+\.(?:m3u8|mpd|mp4|webm)(?:\?[^"'\s]*)?`. Also follow `<iframe>` embeds one level deep when they match a known extractor.

### 28.2 Facebook (guidance — implementation details will drift)
- URL shapes to match: `facebook.com/watch/?v=ID`, `facebook.com/<page>/videos/<ID>`, `facebook.com/reel/<ID>`, `facebook.com/story.php?story_fbid=…`, `facebook.com/share/v/<code>/`, `fb.watch/<code>/`, `m.facebook.com/...`.
- Resolve short links (`fb.watch`, `share/v`) via redirect.
- Public videos: the page HTML typically embeds JSON containing `browser_native_hd_url`, `browser_native_sd_url`, and/or `playable_url`, `playable_url_quality_hd` — extract with regex over the page and `UnescapeJSONString`. Newer layouts embed DASH manifests (`dash_manifest` / `manifest_xml`) inside relay/GraphQL payloads — parse with the MPD parser to get separate HD video + audio.
- Many videos require cookies; when the page shows a login wall (detect by markers such as the `login` form or the absence of video data) return `ErrLoginRequired` with hint: *"use --cookies-from-browser or --cookies"*.
- Use a **desktop browser UA** and, where needed, the `mbasic`/`m.` hosts as fallbacks.
- Expect layout changes every few weeks: keep multiple parsing strategies, ordered, each in its own function with its own fixture.
- Private/group videos: only with valid cookies of an authorized account.

### 28.3 YouTube (guidance)
- URL shapes: `watch?v=`, `youtu.be/`, `/shorts/`, `/live/`, `/embed/`, `/playlist?list=`, `/@handle`, `/channel/ID`, `music.youtube.com/watch`.
- Approach: call the internal player endpoint (`youtubei/v1/player`) with an appropriate **client context** (web, android, ios, tv, etc.—clients differ in what formats they expose and what protections they require). Keep a **client list in config** so it is changeable without recompiling logic.
- Response gives `streamingData.formats` (muxed ≤720p) and `adaptiveFormats` (separate A/V up to 4K+). Each has `itag`, `mimeType`, `bitrate`, `width/height`, `contentLength`, and either `url` or `signatureCipher`.
- `signatureCipher`: obtain the player JS (`base.js`) URL from the watch page/iframe API, extract the signature-decipher function and the `n` (throttling) parameter transform function, run them in **goja**, cache by player ID. Both are frequently changed; keep regex strategies pluggable with tests against several saved `base.js` versions.
- Newer protections may require additional tokens (proof-of-origin style) or logged-in cookies; surface as `ErrLoginRequired`/`ErrExtractor` with clear hints rather than hanging.
- Playlists/channels: use the browse endpoint with continuation tokens; yield `Entry` URLs.
- Age-gated/private videos: need cookies.
- This extractor is **high-maintenance**. Consider the optional strategy of delegating to `yt-dlp` (see §30.4) for YouTube until a native extractor is stable.

---

## 29. Acceptance criteria (Definition of Done for v1)

- [ ] `CGO_ENABLED=0 go build ./cmd/mdl` succeeds on Linux, macOS, Windows.
- [ ] `go vet`, `golangci-lint`, `go test -race ./...` pass; coverage ≥ 70% on `selector`, `template`, `m3u8`, `mpd`, `httpx`, `download`.
- [ ] Direct file download resumes after interruption (integration test).
- [ ] HLS VOD (clear and AES-128) and DASH VOD (clear) download and play.
- [ ] Separate A+V merged with ffmpeg; helpful error when ffmpeg is missing.
- [ ] `-f` grammar passes all examples in §13.2 and a parser fuzz test.
- [ ] `-o` template tests including Windows-reserved names, long names, unicode.
- [ ] Archive + batch + playlist filters work; concurrent processes don't corrupt the archive.
- [ ] Cookies from Netscape file and from at least Chrome + Firefox work.
- [ ] Adding a toy extractor requires only one new file (+ its test); verified by a CI "add-a-site" smoke test that compiles a throwaway extractor.
- [ ] Exit codes per §21.2.
- [ ] `--json`/`-J` output schema stable and documented.
- [ ] Facebook extractor passes fixture tests for public videos and reports login-required properly; YouTube extractor passes fixture tests or delegates (see §30.4).
- [ ] README includes install, quickstart, legal notice, FAQ, contribution guide.

---

## 30. Appendix

### 30.1 Dependency list (go.mod, initial)
```
github.com/spf13/cobra
github.com/spf13/pflag
github.com/pelletier/go-toml/v2
github.com/PuerkitoBio/goquery
github.com/tidwall/gjson
github.com/dop251/goja
github.com/vbauerster/mpb/v8
github.com/fatih/color
github.com/browserutils/kooky
github.com/andybalholm/brotli
golang.org/x/net
golang.org/x/sync
golang.org/x/sys
golang.org/x/time
github.com/stretchr/testify
```

### 30.2 Glossary
- **Extractor**: code that understands one website and produces `MediaInfo`.
- **Format**: one downloadable stream/file variant.
- **Muxed**: video and audio in the same stream/file.
- **HLS**: Apple HTTP Live Streaming (`.m3u8`, segment list).
- **DASH**: MPEG-DASH (`.mpd` XML manifest).
- **Fragment/Segment**: small piece of a stream downloaded separately.
- **Fixture**: saved real server response used for offline tests.
- **Golden file**: expected output stored in the repo and compared by tests.
- **Remux**: rewrite container without re-encoding (`-c copy`).
- **DRM**: encryption requiring a license server; unsupported.

### 30.3 Suggested package-level responsibilities (to avoid cyclic imports)
```
core        <- (no internal imports)
httpx       <- core
manifest/*  <- core
extractor   <- core, httpx, jsrt
extractors  <- core, extractor, httpx, manifest/*
selector    <- core
template    <- core
download    <- core, httpx, manifest/*
mux         <- core
archive     <- (stdlib only)
ui          <- (stdlib + mpb)
cli         <- everything
```
Dependency direction is **downwards only**; `core` must never import another internal package.

### 30.4 ~~Optional strategy: yt-dlp delegation~~ (REMOVED)
**Decision: native-only.** The opt-in `yt-dlp` delegation extractor was removed (see D8 and `CHANGELOG.md`). `mdl` no longer shells out to `yt-dlp`; coverage comes solely from the native extractors (`direct`, `generic_html`, `facebook`, `youtube`). The duration schema stays seconds-based (§6) so `--json` output is unaffected.

### 30.5 Decisions log (record changes here)
| # | Decision | Rationale |
|---|---|---|
| D1 | Go over Python/Rust | single binary, concurrency, quick iteration |
| D2 | ffmpeg external, not reimplemented | scope and quality |
| D3 | Extractors registered via `init()` | adding a site = adding a file |
| D4 | No DRM support | legal and scope |
| D5 | Fixtures-first extractor tests | sites change constantly; offline CI |
| D6 | TOML config | readable, no magic |
| D7 | stdout = data, stderr = messages | pipe-friendly |
| D8 | Native-only; drop the yt-dlp delegation fallback | external Python runtime breaks the single-binary goal; keep coverage growing via native extractors (see §30.4) |

### 30.6 Open questions for the product owner
1. Final binary/project name and Go module path.
2. Is live-stream recording in scope for v1.x?
3. YouTube is native-only (the yt-dlp fallback was removed, D8).
4. Which first 3–5 sites (besides Facebook/YouTube) should be targeted after M9?
5. License (MIT/Apache-2.0/GPL) — affects whether yt-dlp code may be ported (yt-dlp is Unlicense; check each referenced file).

---
*End of specification.*
