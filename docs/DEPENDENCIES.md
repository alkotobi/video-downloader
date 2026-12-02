# Dependencies

All dependencies below are approved by `docs/ADR/0001-dependencies.md` and by `MEDIA_DL_DESIGN.md` §3. All are pure Go (no cgo) and use permissive licenses (MIT/BSD/Apache-2.0/Unlicense).

| Module | Purpose | License |
|---|---|---|
| `github.com/spf13/cobra` (+ `pflag`) | CLI commands and flags | Apache-2.0 |
| `github.com/pelletier/go-toml/v2` | TOML config parsing (predictable, unlike viper) | MIT |
| `github.com/PuerkitoBio/goquery` (+ `golang.org/x/net/html`) | HTML parsing for extractors | BSD-3-Clause |
| `github.com/tidwall/gjson` | Fast JSON access in messy site payloads | MIT |
| `github.com/dop251/goja` | Sandboxed JS for YouTube signature solving | MIT |
| `github.com/vbauerster/mpb/v8` | Concurrent progress bars | MIT |
| `github.com/fatih/color` | TTY colors | MIT |
| `golang.org/x/net` | HTTP/2, brotli-adjacent network helpers, proxy | BSD-3-Clause |
| `golang.org/x/sync` | `errgroup` fan-out | BSD-3-Clause |
| `golang.org/x/sys` | Platform-specific file locking, statfs | BSD-3-Clause |
| `golang.org/x/time` | Rate limiter and token-bucket readers | BSD-3-Clause |

Optional external tool (not a Go dependency): `ffmpeg` for remux/merge.

Browser cookie import (`kooky`) and brotli decoding were deferred: the initial implementation reads Netscape cookie files and Go's transport negotiates gzip/deflate; adding either requires a new ADR.
