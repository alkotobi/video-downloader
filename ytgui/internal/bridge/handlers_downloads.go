package bridge

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// handleDeleteDownloadedFile deletes the file recorded by a history row and
// then removes that row. It refuses directories and paths outside their
// recorded download folder so a malformed row cannot delete arbitrary files.
func (b *Bridge) handleDeleteDownloadedFile(ctx context.Context, _ *RPCRequest, params json.RawMessage) (any, error) {
	s, err := b.historyStore()
	if err != nil {
		return nil, err
	}
	var p DownloadIDParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("downloads.deleteFile: %w", err)
	}
	rec, err := s.Get(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	if rec.File == "" {
		return nil, fmt.Errorf("downloads.deleteFile: no file recorded")
	}
	if err := removeDownloadedFile(rec.File, rec.Folder); err != nil {
		return nil, fmt.Errorf("downloads.deleteFile: %w", err)
	}
	if err := s.Delete(ctx, rec.ID); err != nil {
		return nil, fmt.Errorf("downloads.deleteFile: delete record: %w", err)
	}
	return map[string]any{"ok": true}, nil
}

// removeDownloadedFile removes a regular file and treats an already-missing
// file as success so the stale history row can still be removed.
func removeDownloadedFile(path, folder string) error {
	if path == "" {
		return fmt.Errorf("empty file path")
	}
	if folder == "" {
		return fmt.Errorf("record has no download folder")
	}
	absFile, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve file path: %w", err)
	}
	absFolder, err := filepath.Abs(folder)
	if err != nil {
		return fmt.Errorf("resolve download folder: %w", err)
	}
	rel, err := filepath.Rel(absFolder, absFile)
	if err != nil {
		return fmt.Errorf("check download folder: %w", err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("file is outside its download folder")
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect file: %w", err)
	}
	if info.IsDir() {
		return fmt.Errorf("refusing to delete a directory")
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("remove file: %w", err)
	}
	return nil
}
