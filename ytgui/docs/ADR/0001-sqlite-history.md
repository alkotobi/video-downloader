# 0001 — SQLite-backed download history

Status: proposed

## Context

The History tab was session-only: closing the window discarded every completed
download. Users need durable history with create, read, update, delete, and
clear operations. The app is Go 1.21 and must stay cgo-free; tests must not
require a database server or network.

## Options considered

1. **JSON file** — no dependency, but concurrent download events can interleave
   writes, partial writes can corrupt the file, and filtering/updating rows
   requires loading and rewriting the whole document.
2. **SQLite via `modernc.org/sqlite`** — a pure-Go, cgo-free SQLite driver with
   ACID transactions, indexed queries, and CRUD without a server. Adds a
   dependency tree but keeps deployment to one binary.
3. **BoltDB/Badger-style KV store** — embedded and durable, but no SQL query
   layer and another dependency whose lifecycle is less familiar than SQLite.

## Decision

Use `modernc.org/sqlite v1.34.5` (the latest release supporting Go 1.21) behind
a narrow `internal/history` store. Open one connection with WAL and a busy
timeout so bridge events serialize writes. Persist at
`<data-dir>/history.db`. If opening fails, disable persistence and continue
downloading rather than blocking the app.

## Consequences

Positive: durable history, atomic updates, simple SQL CRUD, no cgo, and no
external service. Negative: a larger module graph and binary and one connection
serializes writes. Additive columns (`caption`, `thumb`) are migrated at open
with `PRAGMA table_info` + `ALTER TABLE`, so existing `history.db` files keep
working. The dependency remains scoped to `internal/history`; the rest of the app
sees only `Store` methods and `Record`.
