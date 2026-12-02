# Dependencies

The default build prefers the Go standard library. This file records every
non-standard dependency and why it is present. Adding a dependency requires an
ADR and an entry here.

## Direct

| Module | Version | License | Why |
|---|---|---|---|
| `github.com/GroupMerhab/nativeView/bindings/go` | local `replace` | project-local | Native window, WebView, and IPC host. |
| `modernc.org/sqlite` | `v1.34.5` | BSD-3-Clause | Pure-Go SQLite driver for durable download history; no cgo. Chosen because v1.34.5 is the newest release compatible with Go 1.21. |

## Indirect (from `modernc.org/sqlite`)

| Module | Version | License |
|---|---|---|
| `github.com/dustin/go-humanize` | `v1.0.1` | MIT |
| `github.com/google/uuid` | `v1.6.0` | BSD-3-Clause |
| `github.com/mattn/go-isatty` | `v0.0.20` | MIT |
| `github.com/ncruces/go-strftime` | `v0.1.9` | MIT |
| `github.com/remyoudompheng/bigfft` | `v0.0.0-20230129092748` | BSD-3-Clause |
| `golang.org/x/sys` | `v0.22.0` | BSD-3-Clause |
| `modernc.org/libc` | `v1.55.3` | BSD-3-Clause |
| `modernc.org/mathutil` | `v1.6.0` | BSD-3-Clause |
| `modernc.org/memory` | `v1.8.0` | BSD-3-Clause |

## Build constraints

- No `cgo` is introduced by the history store; SQLite is compiled from Go.
- `go mod tidy` and `go mod verify` must pass before merging dependency changes.
