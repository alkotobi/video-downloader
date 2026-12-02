package history

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func testStore(t *testing.T) (*Store, *time.Time) {
	t.Helper()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	s, err := OpenWithClock(filepath.Join(t.TempDir(), "history.db"), func() time.Time {
		return now
	})
	if err != nil {
		t.Fatalf("OpenWithClock: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, &now
}

func TestCRUD(t *testing.T) {
	ctx := context.Background()
	s, now := testStore(t)

	first, err := s.Add(ctx, Record{
		Title: "First", Caption: "A caption", Thumb: "https://i/1.jpg",
		URL: "https://v/1", Status: "starting",
	})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if first.ID == 0 || first.CreatedAt == "" || first.UpdatedAt == "" {
		t.Fatalf("Add returned incomplete record: %+v", first)
	}
	if first.Caption != "A caption" || first.Thumb != "https://i/1.jpg" {
		t.Fatalf("Add lost caption/thumb: %+v", first)
	}

	*now = now.Add(time.Hour)
	second, err := s.Add(ctx, Record{Title: "Second", URL: "https://v/2", Status: "running"})
	if err != nil {
		t.Fatalf("Add second: %v", err)
	}

	got, err := s.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 2 || got[0].ID != second.ID || got[1].ID != first.ID {
		t.Fatalf("List order = %+v, want newest first", got)
	}

	*now = now.Add(time.Hour)
	first.Status = "done"
	first.File = "/tmp/first.mp4"
	updated, err := s.Update(ctx, *first)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Status != "done" || updated.File != "/tmp/first.mp4" || updated.UpdatedAt == first.UpdatedAt {
		t.Fatalf("updated = %+v", updated)
	}
	if updated.CreatedAt != first.CreatedAt {
		t.Fatalf("createdAt = %q, want %q", updated.CreatedAt, first.CreatedAt)
	}

	if err := s.Delete(ctx, first.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := s.Delete(ctx, first.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second Delete error = %v, want ErrNotFound", err)
	}

	n, err := s.Clear(ctx)
	if err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if n != 1 {
		t.Fatalf("Clear deleted %d, want 1", n)
	}
	left, err := s.List(ctx)
	if err != nil {
		t.Fatalf("List after clear: %v", err)
	}
	if len(left) != 0 {
		t.Fatalf("List after clear = %+v, want empty", left)
	}
}

func TestListPersistsAcrossReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "nested", "history.db")
	clock := func() time.Time { return time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC) }

	s, err := OpenWithClock(path, clock)
	if err != nil {
		t.Fatalf("OpenWithClock: %v", err)
	}
	if _, err := s.Add(ctx, Record{Title: "Saved", URL: "https://v", Status: "done", File: "/x.mp4"}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	s2, err := OpenWithClock(path, clock)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer s2.Close()
	got, err := s2.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 1 || got[0].Title != "Saved" || got[0].File != "/x.mp4" {
		t.Fatalf("persisted = %+v", got)
	}
}

func TestMarkInterrupted(t *testing.T) {
	ctx := context.Background()
	s, _ := testStore(t)
	for _, status := range []string{"starting", "running", "done"} {
		if _, err := s.Add(ctx, Record{Title: status, Status: status}); err != nil {
			t.Fatalf("Add(%s): %v", status, err)
		}
	}
	n, err := s.MarkInterrupted(ctx)
	if err != nil {
		t.Fatalf("MarkInterrupted: %v", err)
	}
	if n != 2 {
		t.Fatalf("MarkInterrupted changed %d, want 2", n)
	}
	got, err := s.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if got[0].Status != "done" || got[1].Status != "interrupted" || got[2].Status != "interrupted" {
		t.Fatalf("statuses = %q,%q,%q", got[0].Status, got[1].Status, got[2].Status)
	}
}

func TestValidation(t *testing.T) {
	ctx := context.Background()
	s, _ := testStore(t)
	if _, err := s.Add(ctx, Record{}); err == nil {
		t.Fatal("Add with empty status: want error")
	}
	if _, err := s.Update(ctx, Record{}); err == nil {
		t.Fatal("Update with invalid id: want error")
	}
	if err := s.Delete(ctx, 0); err == nil {
		t.Fatal("Delete with invalid id: want error")
	}
	if _, err := s.Update(ctx, Record{ID: 999, Status: "done"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Update missing error = %v, want ErrNotFound", err)
	}
}

func TestLegacySchemaMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open legacy: %v", err)
	}
	_, err = db.Exec(`CREATE TABLE history (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  title TEXT NOT NULL DEFAULT '',
  url TEXT NOT NULL DEFAULT '',
  file TEXT NOT NULL DEFAULT '',
  folder TEXT NOT NULL DEFAULT '',
  format TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL,
  error TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
)`)
	if err == nil {
		_, err = db.Exec(`INSERT INTO history (title, url, status, created_at, updated_at)
VALUES ('Old', 'https://v/old', 'done', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`)
	}
	if cerr := db.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		t.Fatalf("prepare legacy db: %v", err)
	}

	s, err := OpenWithClock(path, func() time.Time {
		return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	})
	if err != nil {
		t.Fatalf("OpenWithClock legacy: %v", err)
	}
	defer s.Close()
	got, err := s.List(context.Background())
	if err != nil {
		t.Fatalf("List legacy: %v", err)
	}
	if len(got) != 1 || got[0].Title != "Old" || got[0].Caption != "" || got[0].Thumb != "" {
		t.Fatalf("legacy row = %+v", got)
	}
	if _, err := s.Add(context.Background(), Record{
		Title: "New", Caption: "cap", Thumb: "https://i/new.jpg", Status: "done",
	}); err != nil {
		t.Fatalf("Add after migration: %v", err)
	}
}

func TestBackfillThumbs(t *testing.T) {
	ctx := context.Background()
	s, _ := testStore(t)
	missing, err := s.Add(ctx, Record{
		Title: "Missing", URL: "https://youtu.be/LPZh9BOjkQs", Status: "done",
	})
	if err != nil {
		t.Fatalf("Add missing: %v", err)
	}
	existing, err := s.Add(ctx, Record{
		Title: "Existing", URL: "https://youtu.be/LPZh9BOjkQs", Status: "done",
		Thumb: "https://i/existing.jpg",
	})
	if err != nil {
		t.Fatalf("Add existing: %v", err)
	}

	var calls []string
	n, err := s.BackfillThumbs(ctx, func(raw string) string {
		calls = append(calls, raw)
		return "https://i/backfilled.jpg"
	})
	if err != nil {
		t.Fatalf("BackfillThumbs: %v", err)
	}
	if n != 1 || len(calls) != 1 {
		t.Fatalf("changed=%d calls=%v, want 1", n, calls)
	}
	got, err := s.Get(ctx, missing.ID)
	if err != nil {
		t.Fatalf("Get missing: %v", err)
	}
	if got.Thumb != "https://i/backfilled.jpg" {
		t.Fatalf("missing.Thumb = %q", got.Thumb)
	}
	got, err = s.Get(ctx, existing.ID)
	if err != nil {
		t.Fatalf("Get existing: %v", err)
	}
	if got.Thumb != "https://i/existing.jpg" {
		t.Fatalf("existing.Thumb = %q", got.Thumb)
	}
}
