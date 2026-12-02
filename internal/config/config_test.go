package config_test

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"mdl/internal/config"
)

func TestLoadScalarsArraysAndExpansion(t *testing.T) {
	dir := t.TempDir()
	lookup := envLookup(map[string]string{
		"HOME":  "/home/mdl-user",
		"CACHE": "/cache",
	})
	path := writeConfig(t, dir, "config.toml", `# settings
format = "bv[height<=720]+ba" # inline comment
retries = 7
sleep_requests = 1.5
embed_metadata = true
min_duration = "2m"
add_header = ["Accept-Language: en-US,en;q=0.9", "X-Test: 1"]
download_archive = "$CACHE/archive.txt"
ffmpeg_location = "~/bin/ffmpeg"
no-check-certificate = true
datebefore = "20260101"
dateafter = "20261231"
`)

	opts, unknown, err := config.Load([]string{path}, lookup)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(unknown) != 0 {
		t.Fatalf("unknown = %v, want none", unknown)
	}
	want := []struct {
		name string
		got  any
		want any
	}{
		{"Format", opts.Format, "bv[height<=720]+ba"},
		{"Retries", opts.Retries, 7},
		{"SleepRequests", opts.SleepRequests, 1.5},
		{"EmbedMetadata", opts.EmbedMetadata, true},
		{"MinDuration", opts.MinDuration, 2 * time.Minute},
		{"AddHeaders", opts.AddHeaders, []string{"Accept-Language: en-US,en;q=0.9", "X-Test: 1"}},
		{"DownloadArchive", opts.DownloadArchive, "/cache/archive.txt"},
		{"FFmpegLocation", opts.FFmpegLocation, "/home/mdl-user/bin/ffmpeg"},
		{"NoCheckCertificate", opts.NoCheckCertificate, true},
		{"DateBefore", opts.DateBefore, "20260101"},
		{"DateAfter", opts.DateAfter, "20261231"},
	}
	for _, tc := range want {
		if !reflect.DeepEqual(tc.got, tc.want) {
			t.Errorf("%s = %#v, want %#v", tc.name, tc.got, tc.want)
		}
	}
}

func TestLoadPaths(t *testing.T) {
	dir := t.TempDir()
	lookup := envLookup(map[string]string{
		"HOME":   "/home/mdl-user",
		"TMPDIR": "/var/tmp",
	})
	path := writeConfig(t, dir, "config.toml", `[paths]
home = "~/Videos/mdl"
temp = "$TMPDIR/mdl"
`)

	opts, unknown, err := config.Load([]string{path}, lookup)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(unknown) != 0 {
		t.Fatalf("unknown = %v, want none", unknown)
	}
	if opts.Paths.Home != "/home/mdl-user/Videos/mdl" {
		t.Errorf("Paths.Home = %q", opts.Paths.Home)
	}
	if opts.Paths.Temp != "/var/tmp/mdl" {
		t.Errorf("Paths.Temp = %q", opts.Paths.Temp)
	}
}

func TestLoadPerExtractorOverrides(t *testing.T) {
	dir := t.TempDir()
	path := writeConfig(t, dir, "config.toml", `[extractor.youtube]
format = "bv*[height<=720]+ba"
retries = 3
prefer_free_formats = true
sleep_requests = 0.5
add_header = ["Referer: https://www.youtube.com"]

[extractor.facebook]
cookies = "~/fb-cookies.txt"
`)

	opts, unknown, err := config.Load([]string{path}, envLookup(map[string]string{"HOME": "/home/mdl-user"}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(unknown) != 0 {
		t.Fatalf("unknown = %v, want none", unknown)
	}
	youtube := opts.Extractor["youtube"]
	want := map[string]any{
		"format":              "bv*[height<=720]+ba",
		"retries":             3,
		"prefer_free_formats": true,
		"sleep_requests":      0.5,
		"add_header":          []string{"Referer: https://www.youtube.com"},
	}
	if !reflect.DeepEqual(youtube, want) {
		t.Fatalf("extractor.youtube = %#v, want %#v", youtube, want)
	}
	if got := opts.Extractor["facebook"]["cookies"]; got != "~/fb-cookies.txt" && got != "/home/mdl-user/fb-cookies.txt" {
		t.Errorf("extractor.facebook.cookies = %#v", got)
	}
}

func TestLoadPrecedence(t *testing.T) {
	dir := t.TempDir()
	early := writeConfig(t, dir, "early.toml", "proxy = \"early\"\nretries = 11\nformat = \"best\"\n")
	late := writeConfig(t, dir, "late.toml", "proxy = \"late\"\nretries = 12\n")

	tests := []struct {
		name        string
		env         map[string]string
		wantProxy   string
		wantRetries int
		wantFormat  string
	}{
		{
			name:        "earlier config overrides later config and defaults",
			wantProxy:   "early",
			wantRetries: 11,
			wantFormat:  "best",
		},
		{
			name:        "environment overrides configs",
			env:         map[string]string{"MDL_PROXY": "env", "MDL_RETRIES": "9"},
			wantProxy:   "env",
			wantRetries: 9,
			wantFormat:  "best",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opts, _, err := config.Load([]string{early, late}, envLookup(tc.env))
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if opts.Proxy != tc.wantProxy {
				t.Errorf("Proxy = %q, want %q", opts.Proxy, tc.wantProxy)
			}
			if opts.Retries != tc.wantRetries {
				t.Errorf("Retries = %d, want %d", opts.Retries, tc.wantRetries)
			}
			if opts.Format != tc.wantFormat {
				t.Errorf("Format = %q, want %q", opts.Format, tc.wantFormat)
			}
		})
	}
}

func TestLoadDefaultsWithNoFiles(t *testing.T) {
	opts, unknown, err := config.Load(nil, envLookup(nil))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(unknown) != 0 {
		t.Fatalf("unknown = %v, want none", unknown)
	}
	if opts.Format != "bv*+ba/b" || opts.Retries != 10 || !opts.NoOverwrites {
		t.Fatalf("defaults not applied: %#v", opts)
	}
}

func TestLoadUnknownKeys(t *testing.T) {
	dir := t.TempDir()
	path := writeConfig(t, dir, "config.toml", `bogus = 1
another = "x"
bogus = 2

[paths]
mystery = "y"

[extractor.youtube]
site_only = "ok"
`)

	_, unknown, err := config.Load([]string{path}, envLookup(nil))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	want := []string{"another", "bogus", "mystery"}
	if !reflect.DeepEqual(unknown, want) {
		t.Fatalf("unknown = %v, want %v", unknown, want)
	}
}

func TestLoadEnvironmentNames(t *testing.T) {
	lookup := envLookup(map[string]string{
		"HOME":                       "/home/mdl-user",
		"MDL_NO_CHECK_CERTIFICATE":   "true",
		"MDL_FORCE_IPV4":             "1",
		"MDL_SOCKET_TIMEOUT":         "12s",
		"MDL_ADD_HEADER":             `["Authorization: Bearer REDACTED"]`,
		"MDL_JSON":                   "true",
		"MDL_GET_ID":                 "true",
		"MDL_FFMPEG_LOCATION":        "~/bin/ffmpeg",
		"MDL_SLEEP_INTERVAL":         "2.5",
		"MDL_IGNORE_UNRELATED_THING": "x",
	})

	opts, unknown, err := config.Load(nil, lookup)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(unknown) != 0 {
		t.Fatalf("unknown = %v, want none", unknown)
	}
	checks := []struct {
		name string
		got  any
		want any
	}{
		{"NoCheckCertificate", opts.NoCheckCertificate, true},
		{"ForceIPv4", opts.ForceIPv4, true},
		{"SocketTimeout", opts.SocketTimeout, 12 * time.Second},
		{"AddHeaders", opts.AddHeaders, []string{"Authorization: Bearer REDACTED"}},
		{"JSON", opts.JSON, true},
		{"GetID", opts.GetID, true},
		{"FFmpegLocation", opts.FFmpegLocation, "/home/mdl-user/bin/ffmpeg"},
		{"SleepInterval", opts.SleepInterval, 2.5},
	}
	for _, tc := range checks {
		if !reflect.DeepEqual(tc.got, tc.want) {
			t.Errorf("%s = %#v, want %#v", tc.name, tc.got, tc.want)
		}
	}
	if opts.Proxy != "" {
		t.Errorf("unrelated env changed Proxy = %q", opts.Proxy)
	}
}

func TestLoadMalformedTOML(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name string
		body string
		want string
	}{
		{"unterminated string", `format = "oops`, "unterminated string"},
		{"invalid bool", "verbose = \"yes\"\n", "invalid bool"},
		{"invalid table header", "[extractor youtube]\n", "invalid table header"},
		{"mixed array", "add_header = [\"ok\", 7]\n", "array must contain only strings"},
		{"invalid duration", "socket_timeout = \"soon\"\n", "invalid duration"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := writeConfig(t, dir, strings.ReplaceAll(tc.name, " ", "_")+".toml", tc.body)
			_, _, err := config.Load([]string{path}, envLookup(nil))
			if err == nil {
				t.Fatal("Load() error = nil, want error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load() error = %q, want substring %q", err, tc.want)
			}
		})
	}
}

func TestLoadSkipsMissingFiles(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.toml")
	existing := writeConfig(t, dir, "existing.toml", "proxy = \"found\"\n")

	opts, unknown, err := config.Load([]string{missing, existing}, envLookup(nil))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(unknown) != 0 {
		t.Fatalf("unknown = %v, want none", unknown)
	}
	if opts.Proxy != "found" {
		t.Errorf("Proxy = %q, want found", opts.Proxy)
	}
}

func TestDefaultPaths(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "xdg"))
	t.Setenv("APPDATA", filepath.Join(dir, "appdata"))

	paths := config.DefaultPaths()
	if len(paths) == 0 || paths[0] != "mdl.toml" {
		t.Fatalf("DefaultPaths() = %v, want mdl.toml first", paths)
	}
	joined := strings.Join(paths, "\n")
	switch runtime.GOOS {
	case "windows":
		want := filepath.Join(dir, "appdata", "mdl", "config.toml")
		if !strings.Contains(joined, want) {
			t.Errorf("DefaultPaths() = %v, want %q", paths, want)
		}
	case "darwin":
		want := filepath.Join(dir, "home", "Library", "Application Support", "mdl", "config.toml")
		if !strings.Contains(joined, want) {
			t.Errorf("DefaultPaths() = %v, want %q", paths, want)
		}
	default:
		want := filepath.Join(dir, "xdg", "mdl", "config.toml")
		if !strings.Contains(joined, want) {
			t.Errorf("DefaultPaths() = %v, want %q", paths, want)
		}
	}
}

func writeConfig(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("WriteFile(%q) error = %v", path, err)
	}
	return path
}

func envLookup(values map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		value, ok := values[name]
		return value, ok
	}
}
