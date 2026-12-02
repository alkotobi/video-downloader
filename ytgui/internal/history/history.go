package history

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrNotFound is returned when an update or delete targets a missing record.
var ErrNotFound = errors.New("history: record not found")

// Record is one persisted download. JSON field names are consumed by the UI.
type Record struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Caption   string `json:"caption,omitempty"`
	Thumb     string `json:"thumb,omitempty"`
	URL       string `json:"url"`
	File      string `json:"file,omitempty"`
	Folder    string `json:"folder,omitempty"`
	Format    string `json:"format,omitempty"`
	Status    string `json:"status"`
	Error     string `json:"error,omitempty"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// Store owns the SQLite connection used for history.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

const createSchema = `
CREATE TABLE IF NOT EXISTS history (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  title      TEXT NOT NULL DEFAULT '',
  caption    TEXT NOT NULL DEFAULT '',
  thumb      TEXT NOT NULL DEFAULT '',
  url        TEXT NOT NULL DEFAULT '',
  file       TEXT NOT NULL DEFAULT '',
  folder     TEXT NOT NULL DEFAULT '',
  format     TEXT NOT NULL DEFAULT '',
  status     TEXT NOT NULL,
  error      TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS history_created_idx ON history(created_at DESC);
`

// Open opens (and creates) the history database at path.
func Open(path string) (*Store, error) {
	return OpenWithClock(path, time.Now)
}

// OpenWithClock opens the history database with an injected clock. Tests pass
// a fake so timestamps and ordering are deterministic.
func OpenWithClock(path string, now func() time.Time) (*Store, error) {
	if now == nil {
		return nil, fmt.Errorf("history: open %q: nil clock", path)
	}
	sqlDB, err := openSQLite(path)
	if err != nil {
		return nil, err
	}
	if _, err := sqlDB.Exec(createSchema); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("history: create schema: %w", err)
	}
	if err := migrateColumns(sqlDB); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return &Store{db: sqlDB, now: now}, nil
}

// Close closes the database. It is safe to call after the app loop exits.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// Add inserts a record and returns it with ID and timestamps filled in. Status
// must be non-empty; title and URL may be empty for partial failures.
func (s *Store) Add(ctx context.Context, rec Record) (*Record, error) {
	if rec.Status == "" {
		return nil, fmt.Errorf("history: add: empty status")
	}
	stamp := s.stamp()
	res, err := s.db.ExecContext(ctx, `
INSERT INTO history (title, caption, thumb, url, file, folder, format, status, error, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rec.Title, rec.Caption, rec.Thumb, rec.URL, rec.File, rec.Folder,
		rec.Format, rec.Status, rec.Error, stamp, stamp)
	if err != nil {
		return nil, fmt.Errorf("history: add: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("history: add id: %w", err)
	}
	rec.ID = id
	rec.CreatedAt = stamp
	rec.UpdatedAt = stamp
	return &rec, nil
}

// List returns records newest-first. It is capped so a long history cannot
// make the UI load unbounded data.
func (s *Store) List(ctx context.Context) ([]Record, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, title, caption, thumb, url, file, folder, format, status, error, created_at, updated_at
FROM history ORDER BY id DESC LIMIT 500`)
	if err != nil {
		return nil, fmt.Errorf("history: list: %w", err)
	}
	defer rows.Close()

	out := make([]Record, 0, 32)
	for rows.Next() {
		var rec Record
		if err := rows.Scan(&rec.ID, &rec.Title, &rec.Caption, &rec.Thumb, &rec.URL,
			&rec.File, &rec.Folder, &rec.Format, &rec.Status, &rec.Error,
			&rec.CreatedAt, &rec.UpdatedAt); err != nil {
			return nil, fmt.Errorf("history: scan: %w", err)
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("history: list rows: %w", err)
	}
	return out, nil
}

// Get returns one record by ID. It returns ErrNotFound when the row is absent.
func (s *Store) Get(ctx context.Context, id int64) (*Record, error) {
	if id <= 0 {
		return nil, fmt.Errorf("history: get: invalid id %d", id)
	}
	var rec Record
	err := s.db.QueryRowContext(ctx, `
SELECT id, title, caption, thumb, url, file, folder, format, status, error, created_at, updated_at
FROM history WHERE id = ?`, id).Scan(
		&rec.ID, &rec.Title, &rec.Caption, &rec.Thumb, &rec.URL, &rec.File,
		&rec.Folder, &rec.Format, &rec.Status, &rec.Error, &rec.CreatedAt, &rec.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("history: get: %w", err)
	}
	return &rec, nil
}

// Update replaces the editable fields of rec (matched by ID) and returns the
// record with a refreshed UpdatedAt. It returns ErrNotFound for a missing row.
func (s *Store) Update(ctx context.Context, rec Record) (*Record, error) {
	if rec.ID <= 0 {
		return nil, fmt.Errorf("history: update: invalid id %d", rec.ID)
	}
	if rec.Status == "" {
		return nil, fmt.Errorf("history: update: empty status")
	}
	var createdAt string
	err := s.db.QueryRowContext(ctx, `SELECT created_at FROM history WHERE id = ?`, rec.ID).Scan(&createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("history: update lookup: %w", err)
	}
	stamp := s.stamp()
	res, err := s.db.ExecContext(ctx, `
UPDATE history SET title = ?, caption = ?, thumb = ?, url = ?, file = ?, folder = ?,
  format = ?, status = ?, error = ?, updated_at = ? WHERE id = ?`,
		rec.Title, rec.Caption, rec.Thumb, rec.URL, rec.File, rec.Folder,
		rec.Format, rec.Status, rec.Error, stamp, rec.ID)
	if err != nil {
		return nil, fmt.Errorf("history: update: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("history: update rows: %w", err)
	}
	if n == 0 {
		return nil, ErrNotFound
	}
	rec.CreatedAt = createdAt
	rec.UpdatedAt = stamp
	return &rec, nil
}

// Delete removes one record by ID. It returns ErrNotFound when no row matched.
func (s *Store) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("history: delete: invalid id %d", id)
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM history WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("history: delete: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("history: delete rows: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Clear removes every history record and returns how many were deleted.
func (s *Store) Clear(ctx context.Context) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM history`)
	if err != nil {
		return 0, fmt.Errorf("history: clear: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("history: clear rows: %w", err)
	}
	return n, nil
}

// BackfillThumbs fills empty thumbnails using resolve(url). It exists for rows
// saved before thumbnails were persisted and performs no I/O beyond SQLite.
func (s *Store) BackfillThumbs(ctx context.Context, resolve func(string) string) (int64, error) {
	if resolve == nil {
		return 0, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, url FROM history WHERE thumb = ''`)
	if err != nil {
		return 0, fmt.Errorf("history: backfill thumbs: %w", err)
	}
	type pending struct {
		id  int64
		url string
	}
	var todo []pending
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.id, &p.url); err != nil {
			rows.Close()
			return 0, fmt.Errorf("history: backfill thumbs scan: %w", err)
		}
		todo = append(todo, p)
	}
	if err := rows.Close(); err != nil {
		return 0, fmt.Errorf("history: backfill thumbs close: %w", err)
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("history: backfill thumbs rows: %w", err)
	}
	var changed int64
	for _, p := range todo {
		thumb := resolve(p.url)
		if thumb == "" {
			continue
		}
		res, err := s.db.ExecContext(ctx, `UPDATE history SET thumb = ? WHERE id = ?`, thumb, p.id)
		if err != nil {
			return changed, fmt.Errorf("history: backfill thumb %d: %w", p.id, err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return changed, fmt.Errorf("history: backfill thumb rows %d: %w", p.id, err)
		}
		changed += n
	}
	return changed, nil
}

// MarkInterrupted marks downloads left starting/running by a previous process
// as interrupted. It returns how many rows changed.
func (s *Store) MarkInterrupted(ctx context.Context) (int64, error) {
	res, err := s.db.ExecContext(ctx, `
UPDATE history SET status = 'interrupted', updated_at = ?
WHERE status IN ('starting', 'running')`, s.stamp())
	if err != nil {
		return 0, fmt.Errorf("history: mark interrupted: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("history: mark interrupted rows: %w", err)
	}
	return n, nil
}

func (s *Store) stamp() string {
	return s.now().UTC().Format(time.RFC3339Nano)
}

// migrateColumns adds columns introduced after the first release. SQLite has
// no ADD COLUMN IF NOT EXISTS, so inspect PRAGMA first.
func migrateColumns(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA table_info(history)`)
	if err != nil {
		return fmt.Errorf("history: inspect schema: %w", err)
	}
	have := map[string]bool{}
	for rows.Next() {
		var cid, notNull, pk int
		var name, typ string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
			rows.Close()
			return fmt.Errorf("history: inspect schema row: %w", err)
		}
		have[name] = true
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("history: inspect schema close: %w", err)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("history: inspect schema rows: %w", err)
	}
	for _, col := range []struct {
		name string
		ddl  string
	}{
		{"caption", `ALTER TABLE history ADD COLUMN caption TEXT NOT NULL DEFAULT ''`},
		{"thumb", `ALTER TABLE history ADD COLUMN thumb TEXT NOT NULL DEFAULT ''`},
	} {
		if have[col.name] {
			continue
		}
		if _, err := db.Exec(col.ddl); err != nil {
			return fmt.Errorf("history: add %s column: %w", col.name, err)
		}
	}
	return nil
}
