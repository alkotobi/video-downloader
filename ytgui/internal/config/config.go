// Package config defines ytgui's runtime configuration and parses it from
// command-line flags and environment variables.
package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"ytgui/internal/yt"
)

// Config holds every tunable for the application. The zero value is not valid;
// use Parse.
type Config struct {
	// Bin is the yt-dlp executable to run (default "yt-dlp" on PATH).
	Bin string
	// DataDir holds the fetched binary and the default download root; the
	// binary lives at <DataDir>/bin/yt-dlp and downloads at
	// <DataDir>/downloads.
	DataDir string
	// OutDir is the target folder for downloads. "-" inherits yt-dlp's default.
	OutDir string
	// Format is the default yt-dlp format selector.
	Format string
	// OutTemplate is the yt-dlp output template (path may be absolute).
	OutTemplate string
	// SearchLimit is the default number of results per search.
	SearchLimit int
	// DevTools opens the WebView inspector on launch.
	DevTools bool
	// Verbose enables debug logging in the Go backend and the webview UI.
	Verbose bool
	// UIPort is the port for the embedded static asset server; 0 picks a free
	// port.
	UIPort int
	// Title, Width, Height define the window.
	Title  string
	Width  int
	Height int
}

// Usage is the help text shown by Parse on -h.
const Usage = `ytgui — a native YouTube downloader built on yt-dlp

Usage:
  ytgui [flags]

Flags:
  --yt-dlp <path>       yt-dlp executable (default: "yt-dlp" on PATH)
  --data-dir <path>     folder for the yt-dlp binary and downloads (default: ./data)
  --out-dir <path>      target folder for downloads (default: <data-dir>/downloads)
  --format <sel>        default format (default: "bestvideo+bestaudio/best")
  --out-template <t>    output template (default: a title+ext template)
  --search-limit <n>    default search result count (default: 30)
  --ui-port <n>         port for the embedded UI server (default: random)
  --open                open the WebView devtools on launch
  --verbose             debug logs in terminal and webview console
  --title <text>        window title
  --width <n>           initial window width
  --height <n>          initial window height
`

// Default out template keeps remote titles (no path traversal) and a sane
// extension suffix.
const defaultOutTemplate = "downloads/%(title)s [%(id)s].%(ext)s"

// Default download root, relative to DataDir.
const defaultDownloadsRel = "downloads"

// Parse builds a Config from args (excluding the program name) and the
// environment. It returns an error suitable for printing to the user.
func Parse(args []string) (*Config, error) {
	fs := flag.NewFlagSet("ytgui", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	exeDir, _ := os.Executable()
	baseData := filepath.Join(dirOrDots(exeDir), "data")

	cfg := &Config{}
	fs.StringVar(&cfg.Bin, "yt-dlp", envOr("YTGUI_YTDLP", "yt-dlp"), "yt-dlp executable")
	fs.StringVar(&cfg.DataDir, "data-dir", envOr("YTGUI_DATA_DIR", baseData), "data directory")
	fs.StringVar(&cfg.OutDir, "out-dir", envOr("YTGUI_OUT_DIR", ""), "download target folder")
	fs.StringVar(&cfg.Format, "format", envOr("YTGUI_FORMAT", "bestvideo+bestaudio/best"), "default format")
	fs.StringVar(&cfg.OutTemplate, "out-template", envOr("YTGUI_OUT_TEMPLATE", defaultOutTemplate), "output template")
	fs.IntVar(&cfg.SearchLimit, "search-limit", envInt("YTGUI_SEARCH_LIMIT", 30), "default search result count")
	fs.IntVar(&cfg.UIPort, "ui-port", envInt("YTGUI_UI_PORT", 0), "static UI port")
	fs.BoolVar(&cfg.DevTools, "open", envBool("YTGUI_DEVTOOLS", false), "open devtools")
	fs.BoolVar(&cfg.Verbose, "verbose", envBool("YTGUI_VERBOSE", false), "verbose debug logs")
	fs.StringVar(&cfg.Title, "title", "YT Gui", "window title")
	fs.IntVar(&cfg.Width, "width", 1180, "window width")
	fs.IntVar(&cfg.Height, "height", 820, "window height")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil, errors.New(Usage)
		}
		return nil, err
	}

	if err := cfg.normalize(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (c *Config) normalize() error {
	c.Bin = strings.TrimSpace(c.Bin)
	if c.Bin == "" {
		c.Bin = "yt-dlp"
	}
	if c.DataDir == "" {
		c.DataDir = "data"
	}
	if abs, err := filepath.Abs(c.DataDir); err == nil {
		c.DataDir = abs
	}
	if c.OutDir == "" {
		c.OutDir = filepath.Join(c.DataDir, defaultDownloadsRel)
	}
	if c.Format == "" {
		c.Format = "bestvideo+bestaudio/best"
	}
	if c.OutTemplate == "" {
		c.OutTemplate = defaultOutTemplate
	}
	if c.SearchLimit < 1 {
		c.SearchLimit = 30
	}
	if c.Width < 480 {
		c.Width = 480
	}
	if c.Height < 360 {
		c.Height = 360
	}
	if c.Title == "" {
		c.Title = "YT Gui"
	}
	return nil
}

// YTConfig derives the yt.Client configuration from this Config.
func (c *Config) YTConfig() yt.Config {
	return yt.Config{Bin: c.Bin, DataDir: c.DataDir}
}

// Downloader returns the shared download target and output template.
func (c *Config) Downloader() (outDir, template string) {
	return c.OutDir, c.OutTemplate
}

// dirOrDots returns the directory of exe, or "." when exe cannot be resolved.
func dirOrDots(exe string) string {
	if exe == "" {
		return "."
	}
	return filepath.Dir(exe)
}

func envOr(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback
	}
	var n int
	if _, err := fmt.Sscanf(v, "%d", &n); err != nil {
		return fallback
	}
	return n
}

func envBool(key string, fallback bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}
