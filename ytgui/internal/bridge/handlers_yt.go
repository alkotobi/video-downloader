package bridge

import (
	"context"
	"encoding/json"
	"fmt"

	"ytgui/internal/history"
	"ytgui/internal/yt"
)

// handleSearch answers yt.search with a flat browse result.
func (b *Bridge) handleSearch(_ context.Context, _ *RPCRequest, params json.RawMessage) (any, error) {
	var p SearchParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("yt.search: %w", err)
	}
	if p.Query == "" {
		return nil, fmt.Errorf("yt.search: empty query")
	}
	if p.N == 0 {
		p.N = b.searchLimit
	}
	return b.client.Search(context.Background(), p.Query, p.N)
}

// handleList answers yt.list (channel or playlist URL) with a browse result.
func (b *Bridge) handleList(_ context.Context, _ *RPCRequest, params json.RawMessage) (any, error) {
	var p ListParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("yt.list: %w", err)
	}
	if p.URL == "" {
		return nil, fmt.Errorf("yt.list: empty url")
	}
	return b.client.List(context.Background(), p.URL)
}

// handleFormats answers yt.formats with the selectable formats for a URL.
func (b *Bridge) handleFormats(_ context.Context, _ *RPCRequest, params json.RawMessage) (any, error) {
	var p FormatsParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("yt.formats: %w", err)
	}
	if p.URL == "" {
		return nil, fmt.Errorf("yt.formats: empty url")
	}
	formats, err := b.client.Formats(context.Background(), p.URL)
	if err != nil {
		return nil, err
	}
	// Always return an object so the UI never has to distinguish [] from nil.
	return map[string]any{"formats": formats}, nil
}

// handleVersion answers yt.version and caches the result for app.info.
func (b *Bridge) handleVersion(_ context.Context, _ *RPCRequest, _ json.RawMessage) (any, error) {
	v, err := b.client.Version(context.Background())
	if err != nil {
		return &VersionResult{Connected: false, Error: err.Error()}, nil
	}
	b.mu.Lock()
	b.info.YtVersion = v
	b.info.YtBinary = b.client.Bin()
	b.info.HasLocalYt = b.client.HasLocal()
	b.mu.Unlock()
	return &VersionResult{Connected: true, Version: v}, nil
}

// handleUpdate answers yt.update by downloading the latest standalone binary.
func (b *Bridge) handleUpdate(ctx context.Context, _ *RPCRequest, _ json.RawMessage) (any, error) {
	if err := b.client.Fetch(ctx); err != nil {
		return nil, err
	}
	b.mu.Lock()
	b.info.YtBinary = b.client.Bin()
	if b.client.HasLocal() {
		b.info.HasLocalYt = true
	} else {
		b.info.HasLocalYt = false
	}
	b.mu.Unlock()
	return map[string]any{"ok": true, "binary": b.info.YtBinary, "hasLocal": b.info.HasLocalYt}, nil
}

// handleDownload answers yt.download by starting a background download. The
// returned job id lets the UI follow progress and cancel it.
func (b *Bridge) handleDownload(ctx context.Context, _ *RPCRequest, params json.RawMessage) (any, error) {
	var p DownloadParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("yt.download: %w", err)
	}
	if p.URL == "" {
		return nil, fmt.Errorf("yt.download: empty url")
	}
	b.mu.Lock()
	outDir := p.OutDir
	if outDir == "" {
		outDir = b.outDir
	}
	tmpl := p.OutTemplate
	if tmpl == "" {
		tmpl = b.outTemplate
	}
	format := p.Format
	if format == "" {
		format = b.format
	}
	b.mu.Unlock()

	req := yt.DownloadRequest{URL: p.URL, Format: format, Playlist: p.Playlist}
	jobID := b.allocJob()
	b.debugf("bridge: download job=%s url=%s format=%s outDir=%s", jobID, p.URL, format, outDir)

	histRec := history.Record{
		Title:   historyTitle(p.Title, p.URL),
		Caption: p.Caption,
		Thumb:   p.Thumb,
		URL:     p.URL,
		Folder:  outDir,
		Format:  format,
		Status:  "starting",
	}
	var historyID int64
	if b.History != nil {
		saved, herr := b.History.Add(ctx, histRec)
		if herr != nil {
			b.debugf("bridge: history add job=%s failed: %v", jobID, herr)
		} else {
			historyID = saved.ID
			histRec = *saved
		}
	}

	sink := func(prog yt.Progress) {
		prog.JobID = jobID
		b.emitBusType(EventTypeProgress, prog)
		if prog.Done {
			file := prog.File
			if file == "" {
				file = prog.Filename
			}
			b.debugf("bridge: download job=%s done status=%s file=%s err=%s",
				jobID, prog.Status, file, prog.Error)
			res := DownloadResult{
				JobID:     jobID,
				Status:    prog.Status,
				File:      file,
				Err:       prog.Error,
				HistoryID: historyID,
				Title:     histRec.Title,
				Caption:   histRec.Caption,
				Thumb:     histRec.Thumb,
				URL:       histRec.URL,
				Folder:    histRec.Folder,
				Format:    histRec.Format,
			}
			if historyID > 0 {
				rec := histRec
				rec.File = file
				rec.Status = prog.Status
				rec.Error = prog.Error
				if _, herr := b.History.Update(context.Background(), rec); herr != nil {
					b.debugf("bridge: history update job=%s failed: %v", jobID, herr)
				}
			}
			b.emitBusType(EventTypeDone, res)
			b.removeJob(jobID)
		}
	}

	job, err := b.client.Download(context.Background(), req, outDir, tmpl, sink)
	if err != nil {
		b.debugf("bridge: download job=%s failed to start: %v", jobID, err)
		if historyID > 0 {
			rec := histRec
			rec.Status = "error"
			rec.Error = err.Error()
			if _, herr := b.History.Update(context.Background(), rec); herr != nil {
				b.debugf("bridge: history error update job=%s failed: %v", jobID, herr)
			}
		}
		b.removeJob(jobID)
		return nil, fmt.Errorf("yt.download: %w", err)
	}
	b.setJob(jobID, job)
	if state := job.State(); state != "starting" && state != "running" {
		b.removeJob(jobID)
	}
	return &DownloadResult{
		JobID: jobID, Status: "starting", HistoryID: historyID,
		Title: histRec.Title, Caption: histRec.Caption, Thumb: histRec.Thumb,
		URL: histRec.URL, Folder: histRec.Folder, Format: histRec.Format,
	}, nil
}

// historyTitle prefers the human title, then the URL, then a stable fallback.
func historyTitle(title, url string) string {
	if title != "" {
		return title
	}
	if url != "" {
		return url
	}
	return "download"
}

// handleCancel answers yt.cancel by cancelling a running download.
func (b *Bridge) handleCancel(_ context.Context, _ *RPCRequest, params json.RawMessage) (any, error) {
	var p CancelParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("yt.cancel: %w", err)
	}
	b.mu.Lock()
	job, ok := b.jobs[p.JobID]
	b.mu.Unlock()
	if !ok {
		b.debugf("bridge: cancel job=%s not running", p.JobID)
		return map[string]any{"cancelled": false}, nil
	}
	b.debugf("bridge: cancel job=%s", p.JobID)
	job.Cancel()
	return map[string]any{"cancelled": true}, nil
}
