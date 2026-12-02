package bridge

import (
	"context"
	"encoding/json"
	"fmt"

	"ytgui/internal/history"
)

// historyStore returns the configured store or an actionable error.
func (b *Bridge) historyStore() (*history.Store, error) {
	if b.History == nil {
		return nil, fmt.Errorf("history: persistence unavailable")
	}
	return b.History, nil
}

// handleHistoryList answers history.list with records newest-first.
func (b *Bridge) handleHistoryList(ctx context.Context, _ *RPCRequest, _ json.RawMessage) (any, error) {
	s, err := b.historyStore()
	if err != nil {
		return nil, err
	}
	recs, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	return recs, nil
}

// handleHistoryAdd answers history.add, inserting a new record.
func (b *Bridge) handleHistoryAdd(ctx context.Context, _ *RPCRequest, params json.RawMessage) (any, error) {
	s, err := b.historyStore()
	if err != nil {
		return nil, err
	}
	var p HistoryParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("history.add: %w", err)
	}
	if p.Title == "" && p.URL == "" {
		return nil, fmt.Errorf("history.add: empty title and url")
	}
	if p.Status == "" {
		p.Status = "starting"
	}
	return s.Add(ctx, history.Record{
		Title: p.Title, Caption: p.Caption, Thumb: p.Thumb, URL: p.URL,
		File: p.File, Folder: p.Folder, Format: p.Format, Status: p.Status, Error: p.Error,
	})
}

// handleHistoryUpdate answers history.update, replacing one row's fields.
func (b *Bridge) handleHistoryUpdate(ctx context.Context, _ *RPCRequest, params json.RawMessage) (any, error) {
	s, err := b.historyStore()
	if err != nil {
		return nil, err
	}
	var p HistoryParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("history.update: %w", err)
	}
	return s.Update(ctx, history.Record{
		ID: p.ID, Title: p.Title, Caption: p.Caption, Thumb: p.Thumb, URL: p.URL,
		File: p.File, Folder: p.Folder, Format: p.Format, Status: p.Status, Error: p.Error,
	})
}

// handleHistoryDelete answers history.delete for one row.
func (b *Bridge) handleHistoryDelete(ctx context.Context, _ *RPCRequest, params json.RawMessage) (any, error) {
	s, err := b.historyStore()
	if err != nil {
		return nil, err
	}
	var p HistoryDeleteParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("history.delete: %w", err)
	}
	if err := s.Delete(ctx, p.ID); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true}, nil
}

// handleHistoryClear answers history.clear, deleting every record.
func (b *Bridge) handleHistoryClear(ctx context.Context, _ *RPCRequest, _ json.RawMessage) (any, error) {
	s, err := b.historyStore()
	if err != nil {
		return nil, err
	}
	n, err := s.Clear(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{"deleted": n}, nil
}
