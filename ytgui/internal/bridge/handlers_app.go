package bridge

import (
	"context"
	"encoding/json"
	"fmt"

	"ytgui/internal/yt"
)

// Job bookkeeping. The mutex that protects b.jobs and b.nextID lives on Bridge.

func (b *Bridge) allocJob() string {
	b.mu.Lock()
	b.nextID++
	id := b.nextID
	b.mu.Unlock()
	return fmt.Sprint(id)
}

func (b *Bridge) setJob(id string, job *yt.Job) {
	b.mu.Lock()
	b.jobs[id] = job
	b.mu.Unlock()
}

func (b *Bridge) removeJob(id string) {
	b.mu.Lock()
	delete(b.jobs, id)
	b.mu.Unlock()
}

// handleInfo answers app.info with the cached application metadata plus the
// live yt-dlp binary version, binary path, and whether a local binary exists.
func (b *Bridge) handleInfo(ctx context.Context, _ *RPCRequest, _ json.RawMessage) (any, error) {
	b.mu.Lock()
	info := b.info
	b.mu.Unlock()
	info.YtBinary = b.client.Bin()
	info.HasLocalYt = b.client.HasLocal()
	if v, err := b.client.Version(ctx); err == nil {
		info.YtVersion = v
	}
	return &info, nil
}

// handleOpenURL answers app.openUrl by opening a URL in the system browser.
func (b *Bridge) handleOpenURL(_ context.Context, _ *RPCRequest, params json.RawMessage) (any, error) {
	var p struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("app.openUrl: %w", err)
	}
	if b.AppWindow == nil || b.AppWindow.OpenURL == nil {
		return nil, fmt.Errorf("app.openUrl: not available on this platform")
	}
	if err := b.AppWindow.OpenURL(p.URL); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true}, nil
}

// handlePickFolder answers app.pickFolder by showing a native folder chooser.
// Cancelling returns an empty path with no error; picking updates the default
// download folder for requests that omit outDir.
func (b *Bridge) handlePickFolder(ctx context.Context, _ *RPCRequest, _ json.RawMessage) (any, error) {
	if b.AppWindow == nil || b.AppWindow.PickFolder == nil {
		return nil, fmt.Errorf("app.pickFolder: not available on this platform")
	}
	path, err := b.AppWindow.PickFolder(ctx)
	if err != nil {
		return nil, fmt.Errorf("app.pickFolder: %w", err)
	}
	if path != "" {
		b.mu.Lock()
		b.outDir = path
		b.info.OutDir = path
		b.mu.Unlock()
	}
	return map[string]any{"path": path}, nil
}

// handleRevealPath answers app.revealPath by selecting a path in Finder.
func (b *Bridge) handleRevealPath(_ context.Context, _ *RPCRequest, params json.RawMessage) (any, error) {
	var p struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("app.revealPath: %w", err)
	}
	if b.AppWindow == nil || b.AppWindow.RevealPath == nil {
		return nil, fmt.Errorf("app.revealPath: not available on this platform")
	}
	if err := b.AppWindow.RevealPath(p.Path); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true}, nil
}

// handleOpenPath answers app.openPath by opening a path in the system file
// manager or default application.
func (b *Bridge) handleOpenPath(_ context.Context, _ *RPCRequest, params json.RawMessage) (any, error) {
	var p struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("app.openPath: %w", err)
	}
	if b.AppWindow == nil || b.AppWindow.OpenPath == nil {
		return nil, fmt.Errorf("app.openPath: not available on this platform")
	}
	if err := b.AppWindow.OpenPath(p.Path); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true}, nil
}
