package httpx

import (
	"net/http"
	"strings"
	"testing"
)

const sampleNetscape = `# Netscape HTTP Cookie File
.example.com	TRUE	/	FALSE	1893456000	sid	abc123
#HttpOnly_.example.com	TRUE	/	TRUE	1893456000	token	REDACTED
`

func TestParseNetscape(t *testing.T) {
	t.Parallel()
	cookies, err := ParseNetscape(strings.NewReader(sampleNetscape))
	if err != nil {
		t.Fatalf("ParseNetscape = %v", err)
	}
	if len(cookies) != 2 {
		t.Fatalf("len(cookies) = %d, want 2", len(cookies))
	}
	if cookies[0].Domain != ".example.com" || cookies[0].Value != "abc123" || cookies[0].Secure {
		t.Fatalf("first cookie = %+v", cookies[0])
	}
	if !cookies[1].HttpOnly || cookies[1].Name != "token" || !cookies[1].Secure {
		t.Fatalf("second cookie = %+v", cookies[1])
	}
}

func TestWriteNetscapeRoundTrip(t *testing.T) {
	t.Parallel()
	var buf strings.Builder
	cookies := []*http.Cookie{{Name: "a", Value: "b", Domain: "example.com", Path: "/"}}
	if err := WriteNetscape(&buf, cookies); err != nil {
		t.Fatalf("WriteNetscape = %v", err)
	}
	got, err := ParseNetscape(strings.NewReader(buf.String()))
	if err != nil || len(got) != 1 || got[0].Value != "b" {
		t.Fatalf("round trip = %+v, %v", got, err)
	}
}
