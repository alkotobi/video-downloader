package yt

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeScript(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "yt-dlp")
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFormatsUsesDumpJSON(t *testing.T) {
	path := writeScript(t, `#!/bin/sh
for a in "$@"; do
  if [ "$a" = "--format" ]; then echo "regressed to --format json" >&2; exit 2; fi
done
echo '{"formats":[{"format_id":"18","ext":"mp4","height":360,"acodec":"aac","vcodec":"avc"}]}'
`)
	f, err := New(Config{Bin: path}).Formats(context.Background(), "https://x/v")
	if err != nil {
		t.Fatalf("Formats: %v", err)
	}
	if len(f) != 1 || f[0].ID != "18" || f[0].Height != 360 {
		t.Errorf("formats = %+v, want one 360p mp4 (id 18)", f)
	}
}

func TestFormatsErrorIncludesStderr(t *testing.T) {
	path := writeScript(t, "#!/bin/sh\necho 'ERROR: video unavailable' >&2\nexit 1\n")
	_, err := New(Config{Bin: path}).Formats(context.Background(), "https://x/v")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "video unavailable") {
		t.Errorf("error = %q, want yt-dlp stderr included", err)
	}
}
