package main

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestPickFolderWith(t *testing.T) {
	tests := []struct {
		name    string
		out     string
		err     error
		want    string
		wantErr bool
	}{
		{name: "selected path is trimmed", out: "/Users/me/Movies\n", want: "/Users/me/Movies"},
		{name: "cancel by exit code", err: &exec.ExitError{Stderr: []byte("execution error: User canceled. (-128)")}},
		{name: "cancel by message", err: &exec.ExitError{Stderr: []byte("User canceled.")}},
		{name: "real failure", err: &exec.ExitError{Stderr: []byte("no display")}, wantErr: true},
		{name: "start failure", err: errors.New("osascript missing"), wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := pickFolderWith(context.Background(), func(context.Context) ([]byte, error) {
				return []byte(tc.out), tc.err
			})
			if tc.wantErr {
				if err == nil {
					t.Fatalf("pickFolderWith() error = nil, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("pickFolderWith() error = %v", err)
			}
			if got != tc.want {
				t.Errorf("pickFolderWith() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPickFolderWithWrapsFailure(t *testing.T) {
	_, err := pickFolderWith(context.Background(), func(context.Context) ([]byte, error) {
		return nil, errors.New("boom")
	})
	if err == nil || !strings.Contains(err.Error(), "choose folder") {
		t.Fatalf("error = %v, want wrapped choose folder", err)
	}
}
