package yt

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

// stderrCap bounds how much of a failing job's stderr we keep for reporting.
const stderrCap = 4096

// listTimeout bounds a browse/search request, which reads a page of metadata.
const listTimeout = 90 * time.Second

// Client wraps a resolved yt-dlp binary plus a data directory for downloads.
type Client struct {
	cfg Config
}

// New creates a Client from the given configuration.
func New(cfg Config) *Client { return &Client{cfg: cfg} }

// Browse is the result of listing a playlist, channel, or search query.
type Browse struct {
	IsPlaylist bool   `json:"isPlaylist"`
	Title      string `json:"title"`
	Items      []Item `json:"items"`
}

// listArgs builds the argument vector for a flat metadata listing of target.
func listArgs(target string) []string {
	return []string{"-J", "--flat-playlist", "--no-warnings", target}
}

// searchArgs builds the argument vector for a YouTube search query.
func searchArgs(query string, n int) []string {
	if n < 1 {
		n = 10
	}
	if n > 100 {
		n = 100
	}
	target := fmt.Sprintf("ytsearch%d:%s", n, strings.TrimSpace(query))
	return append([]string{"-J", "--flat-playlist", "--no-warnings"}, target)
}

// downloadArgs builds the argument vector for a single download job. The
// target URL is always placed last after all flags, guarded from any flag
// prefix the user might paste (for example "--foo").
func downloadArgs(req DownloadRequest, outDir, tmpl string) []string {
	args := []string{
		"--newline",
		"--progress",
		"--no-warnings",
		"--print",
		"after_move:YTGUI_DONE: %(filepath)s",
	}
	if req.Format != "" {
		args = append(args, "--format", req.Format)
	}
	switch {
	case req.Playlist != nil && *req.Playlist:
		args = append(args, "--yes-playlist")
	case req.Playlist != nil && !*req.Playlist:
		args = append(args, "--no-playlist")
	}
	if req.Overwrite {
		args = append(args, "--overwrites")
	} else {
		args = append(args, "--no-overwrites")
	}
	switch {
	case req.OutTemplate != "":
		args = append(args, "--output", req.OutTemplate)
	case outDir != "":
		args = append(args, "--output", outDir+"/"+tmpl)
	}

	// The URL goes last, preceded by a separator so a pasted URL that begins
	// with "-" cannot be read as a flag.
	args = append(args, "--", strings.TrimSpace(req.URL))
	return args
}

// Search runs a YouTube search query and returns its entries.
func (c *Client) Search(ctx context.Context, query string, n int) (*Browse, error) {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	return c.list(ctx, searchArgs(query, n))
}

// List fetches the entries of a playlist, channel, or any media URL.
func (c *Client) List(ctx context.Context, target string) (*Browse, error) {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	return c.list(ctx, listArgs(target))
}

func (c *Client) list(ctx context.Context, args []string) (*Browse, error) {
	cmd := exec.CommandContext(ctx, c.cfg.resolve(), args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("yt: list %q: %w", args[len(args)-1], err)
	}
	return parseBrowse(out.Bytes())
}

// Formats returns the selectable formats of a single media URL.
func (c *Client) Formats(ctx context.Context, target string) ([]Format, error) {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	args := []string{"-J", "--no-warnings", target}
	cmd := exec.CommandContext(ctx, c.cfg.resolve(), args...)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("yt: formats %q: %s", target, msg)
	}
	return parseFormats(out.Bytes())
}

// Download starts a download job in the background, streaming progress to
// onEvent. It returns a handle immediately; onEvent receives a final
// Progress{Done:true} (zero Percent) on completion or error, carrying the
// resolved file path in File or the error in Error.
func (c *Client) Download(ctx context.Context, req DownloadRequest, outDir, tmpl string, onEvent func(Progress)) (*Job, error) {
	jobID := newJobID()
	args := downloadArgs(req, outDir, tmpl)
	jobCtx, cancel := context.WithCancel(ctx)

	cmd := exec.CommandContext(jobCtx, c.cfg.resolve(), args...)
	cmd.Stdin = nil
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("yt: download stdout: %w", err)
	}
	errBuf := &capWriter{buf: &bytes.Buffer{}, n: stderrCap, total: 0}
	cmd.Stderr = errBuf
	configureProcessGroup(cmd)

	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("yt: start download: %w", err)
	}
	// On cancellation, kill the whole process group so ffmpeg children die too.
	go func() {
		<-jobCtx.Done()
		killGroup(cmd)
	}()

	job := newJob(jobID, cmd, cancel, jobCtx)
	job.sink = onEvent
	go job.run(stdout, errBuf)
	return job, nil
}

func newJobID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand failure is a programming-level problem.
		panic(fmt.Sprintf("yt: job id: %v", err))
	}
	return hex.EncodeToString(b[:])
}

// capWriter is an io.Writer that retains only the last n bytes, capping memory
// for unbounded stderr.
type capWriter struct {
	buf   *bytes.Buffer
	n     int
	total int
}

func (w *capWriter) Write(p []byte) (int, error) {
	w.total += len(p)
	if w.buf.Len()+len(p) > w.n {
		w.buf.Reset()
	}
	return w.buf.Write(p)
}

func (w *capWriter) tail() string {
	return strings.TrimSpace(w.buf.String())
}

// ensure io compliance
var _ io.Writer = (*capWriter)(nil)

// Bin returns the resolved executable path.
func (c *Client) Bin() string { return c.cfg.BinPath() }

// HasLocal reports whether a fetched binary already exists in the data dir.
func (c *Client) HasLocal() bool { return c.cfg.HasLocal() }

// Version returns the resolved yt-dlp version on this system.
func (c *Client) Version(ctx context.Context) (string, error) {
	return c.cfg.Version(ctx)
}

// Fetch downloads the standalone binary into the data directory when it is
// missing. It is a no-op when a local binary already exists.
func (c *Client) Fetch(ctx context.Context) error {
	return c.cfg.Fetch(ctx)
}
