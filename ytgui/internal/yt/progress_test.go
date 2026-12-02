package yt

import (
	"strings"
	"testing"
)

func TestSplitStage(t *testing.T) {
	cases := []struct {
		line  string
		stage string
		rest  string
	}{
		{"[download]  12.0% of  1MB at 1MiB/s ETA 00:03", "download", "12.0% of  1MB at 1MiB/s ETA 00:03"},
		{"[Merger] Merging formats into \"x.mp4\"", "Merger", `Merging formats into "x.mp4"`},
		{"no brackets here", "", "no brackets here"},
	}
	for _, tc := range cases {
		stage, rest := splitStage(tc.line)
		if stage != tc.stage {
			t.Errorf("splitStage(%q) stage = %q, want %q", tc.line, stage, tc.stage)
		}
		if rest != tc.rest {
			t.Errorf("splitStage(%q) rest = %q, want %q", tc.line, rest, tc.rest)
		}
	}
}

func TestParseProgressDownload(t *testing.T) {
	p, isFile, ok := parseProgress("[download]  42.3% of  10.50MiB at  2.30MiB/s ETA 00:03")
	if !ok {
		t.Fatal("expected recognized progress line")
	}
	if isFile {
		t.Error("did not expect file token")
	}
	if p.Percent != 42.3 {
		t.Errorf("percent = %v, want 42.3", p.Percent)
	}
	if p.Speed != "2.30MiB/s" {
		t.Errorf("speed = %q, want 2.30MiB/s", p.Speed)
	}
	if p.ETA != "00:03" {
		t.Errorf("eta = %q, want 00:03", p.ETA)
	}
}

func TestParseProgressDoneFile(t *testing.T) {
	p, isFile, ok := parseProgress("YTGUI_DONE: /home/user/Video.mp4")
	if !ok || !isFile {
		t.Fatal("expected done-file token")
	}
	if p.Filename != "/home/user/Video.mp4" {
		t.Errorf("filename = %q, want /home/user/Video.mp4", p.Filename)
	}
	if p.Stage != "download" {
		t.Errorf("stage = %q, want download", p.Stage)
	}
}

func TestParseProgressStageOnly(t *testing.T) {
	p, _, ok := parseProgress("[Merger] Merging formats")
	if !ok {
		t.Fatal("expected recognized stage line")
	}
	if p.Stage != "Merger" {
		t.Errorf("stage = %q, want Merger", p.Stage)
	}
	if !strings.Contains(p.Status, "Merging") {
		t.Errorf("status = %q, want it to contain Merging", p.Status)
	}
	if p.Percent != 0 {
		t.Errorf("percent = %v, want 0 for non-download stage", p.Percent)
	}
}

func TestParseProgressIgnore(t *testing.T) {
	if _, _, ok := parseProgress("this is not progress"); ok {
		t.Error("expected unrecognized line to return ok=false")
	}
}

func TestDoneFile(t *testing.T) {
	if f := doneFile("other: /x"); f != "" {
		t.Errorf("doneFile = %q, want empty", f)
	}
	if f := doneFile("YTGUI_DONE: /a/b.mp4"); f != "/a/b.mp4" {
		t.Errorf("doneFile = %q, want /a/b.mp4", f)
	}
}
