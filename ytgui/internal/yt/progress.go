package yt

import (
	"bufio"
	"context"
	"errors"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// Progress is a single status emission for a running download job. When Done is
// true, File carries the resolved output path on success or Error is set on
// failure.
type Progress struct {
	JobID    string  `json:"jobId"`
	Percent  float64 `json:"percent"`
	Speed    string  `json:"speed,omitempty"`
	ETA      string  `json:"eta,omitempty"`
	Stage    string  `json:"stage,omitempty"`
	Status   string  `json:"status"`
	Filename string  `json:"filename,omitempty"`
	Done     bool    `json:"done"`
	Error    string  `json:"error,omitempty"`
	File     string  `json:"file,omitempty"`
}

// Job handles a background download. It is safe for concurrent use by the
// bridge's goroutines and the progress-reading goroutine.
type Job struct {
	ID string

	mu     sync.Mutex
	cmd    *exec.Cmd
	cancel context.CancelFunc
	ctx    context.Context
	sink   func(Progress)
	state  string
	result Result
}

// newJob constructs a Job bound to a process and a cancellable context.
func newJob(id string, cmd *exec.Cmd, cancel context.CancelFunc, ctx context.Context) *Job {
	return &Job{ID: id, cmd: cmd, cancel: cancel, ctx: ctx, state: "starting"}
}

// State reports the job's last known state: starting, running, done, error,
// cancelled.
func (j *Job) State() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.state
}

// Result returns the terminal result; it is meaningful only after the job
// finishes.
func (j *Job) Result() Result {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.result
}

// Cancel stops the job, killing its process. It is idempotent.
func (j *Job) Cancel() {
	j.mu.Lock()
	cancel := j.cancel
	j.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// run reads yt-dlp's progress stream, relays it to the job's sink, and emits a
// terminal Done emission when the process exits.
func (j *Job) run(stdout interface{ Read([]byte) (int, error) }, stderr *capWriter) {
	j.setState("running")
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)

	var file string
	for scanner.Scan() {
		p, isFile, ok := parseProgress(scanner.Text())
		if !ok {
			continue
		}
		p.JobID = j.ID
		if isFile {
			file = p.Filename
		}
		j.sink(p)
	}

	j.setState("done")
	err := j.cmd.Wait()
	if errors.Is(j.ctx.Err(), context.Canceled) {
		j.setState("cancelled")
		j.store(Result{JobID: j.ID, Status: "cancelled", Error: "cancelled"})
		j.terminal(Progress{Done: true, Status: "cancelled", Error: "cancelled"})
		return
	}
	if err != nil {
		msg := strings.TrimSpace(stderr.tail())
		if msg == "" {
			msg = err.Error()
		}
		j.store(Result{JobID: j.ID, Status: "error", Error: msg})
		j.terminal(Progress{Done: true, Status: "error", Error: msg})
		return
	}
	j.store(Result{JobID: j.ID, Status: "done", File: file})
	j.terminal(Progress{Done: true, Status: "done", File: file})
}

// terminal emits a final progress emission.
func (j *Job) terminal(p Progress) {
	p.JobID = j.ID
	if j.sink != nil {
		j.sink(p)
	}
}

// setState records the current state.
func (j *Job) setState(s string) {
	j.mu.Lock()
	j.state = s
	j.mu.Unlock()
}

// store records the terminal result.
func (j *Job) store(r Result) {
	j.mu.Lock()
	j.result = r
	j.mu.Unlock()
}

// doneMarker prefixes the terminal line yt-dlp prints via --print-after-download.
const doneMarker = "YTGUI_DONE: "

// reDownloadPercent captures the leading "xx.x%" token from a download line.
var reDownloadPercent = regexp.MustCompile(`^([0-9.]+)%`)

// reSpeed captures the "at  2.30MiB/s" speed token.
var reSpeed = regexp.MustCompile(`at\s+([0-9.]+[KMGT]?i?B/s)`)

// reETA captures the "ETA 00:03" token.
var reETA = regexp.MustCompile(`ETA\s+([0-9]{2}(:[0-9]{2}){1,2})`)

// parseProgress inspects one line of yt-dlp output. It returns the parsed
// Progress, whether the line carried a file path, and whether any
// recognizable progress token was present.
func parseProgress(line string) (Progress, bool, bool) {
	if f := doneFile(line); f != "" {
		return Progress{Filename: f, Stage: "download"}, true, true
	}
	stage, rest := splitStage(line)
	if stage == "" {
		return Progress{}, false, false
	}
	if stage == "download" {
		return parseDownload(rest), false, true
	}
	// Merger, ExtractAudio, ConvertSubtitles, ...
	return Progress{Stage: stage, Status: rest}, false, true
}

func doneFile(line string) string {
	if !strings.HasPrefix(line, doneMarker) {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(line, doneMarker))
}

func splitStage(line string) (stage, rest string) {
	i := strings.Index(line, "[")
	if i < 0 {
		return "", line
	}
	j := strings.Index(line[i:], "]")
	if j < 0 {
		return "", line
	}
	return strings.TrimSpace(line[i+1 : i+j]), strings.TrimSpace(line[i+j+1:])
}

func parseDownload(rest string) Progress {
	p := Progress{Stage: "download", Status: rest}
	if m := reDownloadPercent.FindStringSubmatch(rest); len(m) > 1 {
		if f, err := strconv.ParseFloat(m[1], 64); err == nil {
			p.Percent = f
		}
	}
	if m := reSpeed.FindStringSubmatch(rest); len(m) > 1 {
		p.Speed = m[1]
	}
	if m := reETA.FindStringSubmatch(rest); len(m) > 1 {
		p.ETA = m[1]
	}
	return p
}
