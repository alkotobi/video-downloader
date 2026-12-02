// Package history persists download history in SQLite. The SQLite driver is
// pure Go (modernc.org/sqlite), so the package works with CGO disabled.
//
// Records are created when a download starts, updated when it finishes or
// fails, and deleted from the History tab. The store is safe for concurrent
// use by the bridge (database/sql serializes access on one connection).
package history
