// youtube_sig.go contains YouTube signature decipher helpers (pluggable strategies).
package extractors

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"mdl/internal/jsrt"
)

var ytPlayerJSRe = regexp.MustCompile(`"jsUrl"\s*:\s*"([^"]+)"|/s/player/[A-Za-z0-9_-]+/[A-Za-z0-9_./-]*base\.js`)

func extractPlayerJSURL(page, pageURL string) string {
	m := ytPlayerJSRe.FindStringSubmatch(page)
	if len(m) == 0 {
		return ""
	}
	raw := m[0]
	if len(m) > 1 && m[1] != "" {
		raw = m[1]
	}
	raw = strings.ReplaceAll(raw, `\/`, `/`)
	if strings.HasPrefix(raw, "//") {
		return "https:" + raw
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	base, err := url.Parse(pageURL)
	if err != nil {
		return ""
	}
	ref, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return base.ResolveReference(ref).String()
}

type sigStrategy func(playerJS, cipher string) (string, error)

func decipherSignature(rt *jsrt.Runtime, playerJS, cipher string) (string, error) {
	if rt == nil {
		return "", fmt.Errorf("missing js runtime")
	}
	strategies := []sigStrategy{
		decipherByDecipherFunc,
		decipherByObjectSig,
	}
	var lastErr error
	for _, s := range strategies {
		out, err := s(playerJS, cipher)
		if err == nil && out != "" {
			return evalDecipher(rt, playerJS, out, cipher)
		}
		if err != nil {
			lastErr = err
		}
	}
	if lastErr != nil {
		return "", lastErr
	}
	return "", fmt.Errorf("no signature strategy matched")
}

func decipherByDecipherFunc(playerJS, _ string) (string, error) {
	// Matches: function decipher(s){return ...} or function(a){a=a.split("")...;return a.join("")}
	re := regexp.MustCompile(`function\s+(decipher|[A-Za-z_$][\w$]*)\s*\((\w)\)\s*\{([^}]*(?:\{[^}]*\}[^}]*)*)\}`)
	for _, m := range re.FindAllStringSubmatch(playerJS, -1) {
		body := m[3]
		if strings.Contains(body, "split") && strings.Contains(body, "join") {
			return m[1], nil
		}
	}
	return "", fmt.Errorf("decipher function not found")
}

func decipherByObjectSig(playerJS, _ string) (string, error) {
	// Matches: var X={sig:function(n){...}}; ... X.sig(
	re := regexp.MustCompile(`([A-Za-z_$][\w$]*)\s*=\s*\{[^}]*sig\s*:\s*function\s*\(\w+\)`)
	if m := re.FindStringSubmatch(playerJS); len(m) > 1 {
		return m[1] + ".sig", nil
	}
	return "", fmt.Errorf("object sig not found")
}

func evalDecipher(rt *jsrt.Runtime, playerJS, funcExpr, cipher string) (string, error) {
	if err := rt.Set("sigInput", cipher); err != nil {
		return "", err
	}
	// Provide the player JS as context, then call the discovered function.
	// We wrap in an IIFE to avoid leaking globals beyond what playerJS defines.
	program := playerJS + "\n;(" + funcExpr + ")(sigInput);"
	v, err := rt.RunString(program)
	if err != nil {
		return "", fmt.Errorf("run decipher: %w", err)
	}
	out := strings.TrimSpace(v.String())
	if out == "" || out == "undefined" || out == "null" {
		return "", fmt.Errorf("decipher returned empty")
	}
	return out, nil
}

func parseSignatureCipher(raw string) (cipher, sp, urlStr string, err error) {
	q, err := url.ParseQuery(raw)
	if err != nil {
		return "", "", "", err
	}
	cipher = q.Get("s")
	if cipher == "" {
		cipher = q.Get("sig")
	}
	sp = q.Get("sp")
	if sp == "" {
		sp = "signature"
	}
	urlStr = q.Get("url")
	if urlStr == "" {
		return "", "", "", fmt.Errorf("missing url in signatureCipher")
	}
	if cipher == "" {
		return "", "", "", fmt.Errorf("missing signature in signatureCipher")
	}
	return cipher, sp, urlStr, nil
}

func applySignature(streamURL, sp, sig string) (string, error) {
	u, err := url.Parse(streamURL)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set(sp, sig)
	u.RawQuery = q.Encode()
	return u.String(), nil
}
