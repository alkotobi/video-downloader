//go:build unix

package yt

import (
	"os/exec"
	"syscall"
)

// configureProcessGroup makes the yt-dlp process a group leader so that a
// cancellation can kill yt-dlp and every child it spawns (for example ffmpeg)
// in one signal.
func configureProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killGroup signals the process group of cmd so its children die with it.
func killGroup(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}
