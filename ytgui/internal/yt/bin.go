package yt

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// releaseBaseURL is the stable GitHub "latest" download location for the
// official yt-dlp standalone binary.
const releaseBaseURL = "https://github.com/yt-dlp/yt-dlp/releases/latest/download/"

// Config controls how the yt-dlp binary is resolved and (optionally) fetched.
type Config struct {
	// Bin is an explicit executable path. It takes precedence over the
	// data-directory binary and PATH lookup.
	Bin string
	// DataDir holds the fetched binary and downloads; the binary lives at
	// <DataDir>/bin/yt-dlp[.exe]. Empty disables the local-binary lookup and
	// the Fetch operation.
	DataDir string
	// HTTPClient is used by Fetch; the default client is used when nil.
	HTTPClient *http.Client
}

// binName returns the platform-appropriate executable name.
func binName() string {
	if runtime.GOOS == "windows" {
		return "yt-dlp.exe"
	}
	return "yt-dlp"
}

// localBin returns the path of the data-directory binary without stat'ing it.
func (c Config) localBin() string {
	if c.DataDir == "" {
		return ""
	}
	return filepath.Join(c.DataDir, "bin", binName())
}

// resolve finds the yt-dlp executable to run: the explicitly configured binary,
// otherwise the data-directory binary when it exists, otherwise the PATH name.
func (c Config) resolve() string {
	if strings.TrimSpace(c.Bin) != "" {
		return c.Bin
	}
	if local := c.localBin(); local != "" {
		if _, err := os.Stat(local); err == nil {
			return local
		}
	}
	return binName()
}

// BinPath reports the resolved executable path.
func (c Config) BinPath() string { return c.resolve() }

// HasLocal reports whether a fetched binary already exists in DataDir.
func (c Config) HasLocal() bool {
	local := c.localBin()
	if local == "" {
		return false
	}
	_, err := os.Stat(local)
	return err == nil
}

// Version runs `yt-dlp --version` and returns the trimmed output.
func (c Config) Version(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := c.run(ctx, "--version")
	if err != nil {
		return "", fmt.Errorf("yt: version: %w", err)
	}
	return strings.TrimSpace(out), nil
}

// run executes yt-dlp with the given arguments and returns captured stdout.
func (c Config) run(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, c.resolve(), args...)
	out, err := cmd.Output()
	if err != nil {
		return string(out), fmt.Errorf("yt: %v: %w", strings.Join(args, " "), err)
	}
	return string(out), nil
}

// Fetch downloads the current official yt-dlp binary into DataDir/bin. It is a
// no-op when DataDir is empty or a usable local binary already exists.
func (c Config) Fetch(ctx context.Context) error {
	local := c.localBin()
	if local == "" {
		return fmt.Errorf("yt: fetch: no data dir configured")
	}
	if _, err := os.Stat(local); err == nil {
		return nil // already present
	}
	if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
		return fmt.Errorf("yt: fetch: %w", err)
	}
	client := c.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Minute}
	}
	url := releaseBaseURL + binName()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("yt: fetch: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("yt: fetch download: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("yt: fetch: server returned %s", resp.Status)
	}

	tmp := local + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return fmt.Errorf("yt: fetch: %w", err)
	}
	if n, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("yt: fetch copy: %w (%d bytes)", err, n)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(tmp, 0o755); err != nil {
			os.Remove(tmp)
			return err
		}
	}
	if err := os.Rename(tmp, local); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("yt: fetch install: %w", err)
	}
	return nil
}
