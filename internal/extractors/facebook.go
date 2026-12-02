// facebook.go extracts public and cookie-gated Facebook video URLs.
package extractors

import (
	"context"
	"log/slog"
	"net/url"
	"regexp"
	"strings"

	"mdl/internal/core"
	"mdl/internal/extractor"
	"mdl/internal/httpx"
	"mdl/internal/manifest/mpd"
)

func init() { extractor.Register(&facebookExtractor{}) }

var (
	fbHostRe = regexp.MustCompile(`(?i)(^|\.)((facebook|fb)\.com|fb\.watch)$`)
	fbIDRe   = regexp.MustCompile(`(?i)(?:/videos/|/reel/|[?&]v=|[?&]story_fbid=)(\d+)`)
	fbShare  = regexp.MustCompile(`(?i)/(?:share/v|share/r)/([A-Za-z0-9_-]+)`)
)

const fbDesktopUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36"

// facebookExtractor handles Facebook watch, video, reel, story, share and fb.watch URLs.
type facebookExtractor struct{}

func (e *facebookExtractor) Name() string { return "facebook" }

func (e *facebookExtractor) Match(u *url.URL) bool {
	if u == nil || !fbHostRe.MatchString(u.Hostname()) {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "fb.watch" {
		return true
	}
	path := u.EscapedPath()
	if fbIDRe.MatchString(u.String()) || fbShare.MatchString(path) {
		return true
	}
	return strings.Contains(path, "/watch")
}

func (e *facebookExtractor) NeedsLogin() bool { return false }

func (e *facebookExtractor) Extract(ctx context.Context, rawURL string, deps *extractor.Deps) (*core.Result, error) {
	if deps == nil || deps.HTTP == nil {
		return nil, &core.ExtractorError{Extractor: e.Name(), URL: rawURL, Err: core.ErrExtractor, Hint: "missing http client"}
	}
	resolved, err := e.resolveURL(ctx, rawURL, deps)
	if err != nil {
		return nil, err
	}
	page, err := e.fetchPage(ctx, resolved, deps)
	if err != nil {
		return nil, err
	}
	if isFacebookLoginWall(page) {
		return nil, &core.ExtractorError{Extractor: e.Name(), URL: rawURL, Err: core.ErrLoginRequired, Hint: "use --cookies-from-browser or --cookies"}
	}
	id := extractFacebookID(resolved, page)
	info := &core.MediaInfo{
		ID:         id,
		Extractor:  e.Name(),
		WebpageURL: resolved,
		Title:      extractFacebookTitle(page, id),
	}
	e.addStrategies(page, resolved, info, deps.Log)
	if len(info.Formats) == 0 {
		return nil, &core.ExtractorError{Extractor: e.Name(), URL: rawURL, Err: core.ErrExtractor, Hint: "no video data found; site layout may have changed"}
	}
	if err := info.Validate(); err != nil {
		return nil, &core.ExtractorError{Extractor: e.Name(), URL: rawURL, Err: core.ErrExtractor, Hint: err.Error()}
	}
	return &core.Result{Single: info}, nil
}

func (e *facebookExtractor) resolveURL(ctx context.Context, rawURL string, deps *extractor.Deps) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", &core.ExtractorError{Extractor: e.Name(), URL: rawURL, Err: core.ErrUnsupportedURL}
	}
	host := strings.ToLower(u.Hostname())
	if host == "fb.watch" || strings.Contains(u.EscapedPath(), "/share/") {
		final, err := deps.HTTP.ResolveRedirect(ctx, rawURL)
		if err == nil && final != "" {
			return final, nil
		}
	}
	return rawURL, nil
}

func (e *facebookExtractor) fetchPage(ctx context.Context, rawURL string, deps *extractor.Deps) (string, error) {
	ro := []httpx.ReqOpt{httpx.WithHeader("User-Agent", fbDesktopUA), httpx.WithReferer("https://www.facebook.com/")}
	page, err := deps.HTTP.GetString(ctx, rawURL, ro...)
	if err == nil && page != "" {
		return page, nil
	}
	mbasic := toMbasicURL(rawURL)
	if mbasic == rawURL {
		if err != nil {
			return "", &core.ExtractorError{Extractor: e.Name(), URL: rawURL, Err: core.ErrExtractor, Hint: err.Error()}
		}
		return page, nil
	}
	page2, err2 := deps.HTTP.GetString(ctx, mbasic, ro...)
	if err2 != nil {
		if err != nil {
			return "", &core.ExtractorError{Extractor: e.Name(), URL: rawURL, Err: core.ErrExtractor, Hint: err.Error()}
		}
		return "", &core.ExtractorError{Extractor: e.Name(), URL: rawURL, Err: core.ErrExtractor, Hint: err2.Error()}
	}
	return page2, nil
}

func (e *facebookExtractor) addStrategies(page, pageURL string, info *core.MediaInfo, log *slog.Logger) {
	if log == nil {
		log = slog.Default()
	}
	if n := addFacebookEmbeddedFormats(page, pageURL, info); n > 0 {
		log.Debug("facebook: embedded strategy", "formats", n)
	}
	if len(info.Formats) == 0 {
		if n := addFacebookDASHFormats(page, pageURL, info); n > 0 {
			log.Debug("facebook: dash strategy", "formats", n)
		}
	}
	if len(info.Formats) == 0 {
		if n := addFacebookOGFormat(page, pageURL, info); n > 0 {
			log.Debug("facebook: og strategy", "formats", n)
		}
	}
}

func toMbasicURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "www.facebook.com", "facebook.com", "m.facebook.com", "web.facebook.com":
		u.Host = "mbasic.facebook.com"
		return u.String()
	default:
		return rawURL
	}
}

func isFacebookLoginWall(page string) bool {
	lower := strings.ToLower(page)
	markers := []string{"login_form", "id=\"login_form\"", "name=\"pass\"", "/login/device-based/regular/login"}
	hits := 0
	for _, m := range markers {
		if strings.Contains(lower, m) {
			hits++
		}
	}
	if hits >= 2 {
		return true
	}
	return strings.Contains(lower, "log in to see this video") || strings.Contains(lower, "you must log in to continue")
}

func extractFacebookID(rawURL, page string) string {
	if m := fbIDRe.FindStringSubmatch(rawURL); len(m) > 1 {
		return m[1]
	}
	if m := regexp.MustCompile(`"video_id"\s*:\s*"(\d+)"`).FindStringSubmatch(page); len(m) > 1 {
		return m[1]
	}
	if m := fbShare.FindStringSubmatch(rawURL); len(m) > 1 {
		return m[1]
	}
	return "facebook_video"
}

func extractFacebookTitle(page, fallback string) string {
	if m := regexp.MustCompile(`(?is)<meta[^>]+property=["']og:title["'][^>]+content=["']([^"']+)["']`).FindStringSubmatch(page); len(m) > 1 {
		return strings.TrimSpace(htmlUnescapeLite(m[1]))
	}
	if m := regexp.MustCompile(`(?is)<title>([^<]+)</title>`).FindStringSubmatch(page); len(m) > 1 {
		t := strings.TrimSpace(htmlUnescapeLite(m[1]))
		if t != "" && !strings.EqualFold(t, "facebook") {
			return t
		}
	}
	return fallback
}

func htmlUnescapeLite(s string) string {
	r := strings.NewReplacer("&amp;", "&", "&quot;", "\"", "&#39;", "'", "&lt;", "<", "&gt;", ">")
	return r.Replace(s)
}

func addFacebookEmbeddedFormats(page, pageURL string, info *core.MediaInfo) int {
	type cand struct {
		id, url, quality string
		height           int
	}
	cands := []cand{
		{id: "hd", url: findFacebookURL(page, "browser_native_hd_url", "playable_url_quality_hd"), quality: "hd", height: 720},
		{id: "sd", url: findFacebookURL(page, "browser_native_sd_url", "playable_url"), quality: "sd", height: 360},
	}
	seen := map[string]bool{}
	added := 0
	for _, c := range cands {
		if c.url == "" || seen[c.url] {
			continue
		}
		seen[c.url] = true
		info.Formats = append(info.Formats, core.Format{
			ID: c.id, URL: c.url, Protocol: core.ProtoHTTPS, Type: core.MediaVideoAudio,
			Ext: "mp4", Height: c.height, Note: c.quality,
			Headers: map[string]string{"Referer": pageURL, "User-Agent": fbDesktopUA},
		})
		added++
	}
	return added
}

func findFacebookURL(page string, keys ...string) string {
	for _, key := range keys {
		patterns := []string{
			regexp.QuoteMeta(key) + `"\s*:\s*"([^"]+)"`,
			regexp.QuoteMeta(key) + `&quot;\s*:\s*&quot;([^&]+)&quot;`,
		}
		for _, p := range patterns {
			re := regexp.MustCompile(p)
			if m := re.FindStringSubmatch(page); len(m) > 1 {
				u := extractor.UnescapeJSONString(strings.ReplaceAll(m[1], `\/`, `/`))
				u = htmlUnescapeLite(u)
				if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
					return u
				}
			}
		}
	}
	return ""
}

func addFacebookDASHFormats(page, pageURL string, info *core.MediaInfo) int {
	for _, key := range []string{"dash_manifest", "manifest_xml"} {
		re := regexp.MustCompile(regexp.QuoteMeta(key) + `"\s*:\s*"([^"]+)"`)
		m := re.FindStringSubmatch(page)
		if len(m) < 2 {
			continue
		}
		manifest := extractor.UnescapeJSONString(strings.ReplaceAll(m[1], `\/`, `/`))
		manifest = htmlUnescapeLite(manifest)
		if !strings.Contains(manifest, "<MPD") {
			continue
		}
		parsed, err := mpd.Parse([]byte(manifest), pageURL)
		if err != nil || parsed == nil {
			continue
		}
		fmts := mpd.Formats(parsed)
		if len(fmts) == 0 {
			continue
		}
		for i := range fmts {
			if fmts[i].Headers == nil {
				fmts[i].Headers = map[string]string{}
			}
			fmts[i].Headers["Referer"] = pageURL
			fmts[i].Headers["User-Agent"] = fbDesktopUA
		}
		info.Formats = append(info.Formats, fmts...)
		return len(fmts)
	}
	return 0
}

func addFacebookOGFormat(page, pageURL string, info *core.MediaInfo) int {
	re := regexp.MustCompile(`(?is)<meta[^>]+property=["']og:video(?::url|:secure_url)?["'][^>]+content=["']([^"']+)["']`)
	m := re.FindStringSubmatch(page)
	if len(m) < 2 {
		return 0
	}
	u := htmlUnescapeLite(strings.TrimSpace(m[1]))
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return 0
	}
	info.Formats = append(info.Formats, core.Format{
		ID: "og", URL: u, Protocol: core.ProtoHTTPS, Type: core.MediaVideoAudio, Ext: "mp4",
		Headers: map[string]string{"Referer": pageURL, "User-Agent": fbDesktopUA},
	})
	return 1
}
