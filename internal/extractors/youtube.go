// youtube.go extracts media metadata from YouTube watch/embed/shorts/live URLs.
package extractors

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"strings"

	"time"

	"github.com/tidwall/gjson"

	"mdl/internal/core"
	"mdl/internal/extractor"
	"mdl/internal/httpx"
	"mdl/internal/jsrt"
)

func init() { extractor.Register(&youtubeExtractor{}) }

var (
	ytHostRe = regexp.MustCompile(`(?i)(^|\.)((youtube\.com|youtu\.be|youtube-nocookie\.com|music\.youtube\.com))$`)
	ytIDRe   = regexp.MustCompile(`(?i)(?:v=|/shorts/|/live/|/embed/|youtu\.be/)([A-Za-z0-9_-]{11})`)
)

const ytDesktopUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36"

// youtubeExtractor handles YouTube watch, shorts, live, embed, and youtu.be URLs.
type youtubeExtractor struct{}

func (e *youtubeExtractor) Name() string { return "youtube" }

func (e *youtubeExtractor) Match(u *url.URL) bool {
	if u == nil || !ytHostRe.MatchString(u.Hostname()) {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "youtu.be" {
		return strings.Trim(u.Path, "/") != ""
	}
	path := strings.ToLower(u.EscapedPath())
	if strings.Contains(path, "/playlist") || strings.Contains(path, "/channel/") || strings.HasPrefix(path, "/@") || strings.Contains(path, "/c/") || strings.Contains(path, "/user/") {
		return true // matched so we can return a clean ErrUnsupportedURL
	}
	if strings.Contains(path, "/watch") || strings.Contains(path, "/shorts/") || strings.Contains(path, "/live/") || strings.Contains(path, "/embed/") {
		return true
	}
	if u.Query().Get("v") != "" {
		return true
	}
	return false
}

func (e *youtubeExtractor) Extract(ctx context.Context, rawURL string, deps *extractor.Deps) (*core.Result, error) {
	if deps == nil || deps.HTTP == nil {
		return nil, &core.ExtractorError{Extractor: e.Name(), URL: rawURL, Err: core.ErrExtractor, Hint: "missing http client"}
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, &core.ExtractorError{Extractor: e.Name(), URL: rawURL, Err: core.ErrUnsupportedURL}
	}
	if isYouTubePlaylistOrChannel(u) {
		return nil, &core.ExtractorError{Extractor: e.Name(), URL: rawURL, Err: core.ErrUnsupportedURL, Hint: "playlists and channels are not supported yet"}
	}
	videoID := extractYouTubeID(u)
	if videoID == "" {
		return nil, &core.ExtractorError{Extractor: e.Name(), URL: rawURL, Err: core.ErrUnsupportedURL}
	}
	watchURL := "https://www.youtube.com/watch?v=" + url.QueryEscape(videoID)
	fetchURL := watchURL
	if isLoopbackHost(u.Hostname()) {
		fetchURL = rawURL
	}
	page, err := deps.HTTP.GetString(ctx, fetchURL, httpx.WithHeader("User-Agent", ytDesktopUA), httpx.WithHeader("Accept-Language", "en-US,en;q=0.9"))
	if err != nil {
		return nil, &core.ExtractorError{Extractor: e.Name(), URL: rawURL, Err: core.ErrExtractor, Hint: err.Error()}
	}
	if isYouTubeLoginWall(page) {
		return nil, &core.ExtractorError{Extractor: e.Name(), URL: rawURL, Err: core.ErrLoginRequired, Hint: "use --cookies-from-browser or --cookies"}
	}
	player, err := extractPlayerResponse(page)
	if err != nil {
		return nil, &core.ExtractorError{Extractor: e.Name(), URL: rawURL, Err: core.ErrExtractor, Hint: err.Error()}
	}
	info := buildYouTubeMediaInfo(player, videoID, watchURL)
	if err := e.resolveSignatures(ctx, page, watchURL, info, deps); err != nil {
		depsLog(deps).Debug("youtube: signature resolution failed", "err", err)
	}
	if len(info.Formats) == 0 {
		status := player.Get("playabilityStatus.status").String()
		reason := player.Get("playabilityStatus.reason").String()
		if status != "" && status != "OK" {
			return nil, &core.ExtractorError{Extractor: e.Name(), URL: rawURL, Err: core.ErrExtractor, Hint: strings.TrimSpace(status + ": " + reason)}
		}
		if hasCipherOnlyFormats(player) {
			return nil, &core.ExtractorError{Extractor: e.Name(), URL: rawURL, Err: core.ErrExtractor, Hint: "formats require signature solving; watch-page returned cipher-only formats and player JS could not be resolved"}
		}
		if hasSABROnlyFormats(player) {
			return nil, &core.ExtractorError{Extractor: e.Name(), URL: rawURL, Err: core.ErrExtractor, Hint: "YouTube returned server-side ABR (SABR) formats without a direct URL; this extractor does not yet implement the innertube streaming path"}
		}
		return nil, &core.ExtractorError{Extractor: e.Name(), URL: rawURL, Err: core.ErrNoFormats}
	}
	if err := info.Validate(); err != nil {
		return nil, &core.ExtractorError{Extractor: e.Name(), URL: rawURL, Err: core.ErrExtractor, Hint: err.Error()}
	}
	return &core.Result{Single: info}, nil
}

func isYouTubePlaylistOrChannel(u *url.URL) bool {
	path := strings.ToLower(u.EscapedPath())
	if strings.Contains(path, "/playlist") || strings.Contains(path, "/channel/") || strings.HasPrefix(path, "/@") || strings.Contains(path, "/c/") || strings.Contains(path, "/user/") {
		if u.Query().Get("v") == "" && !strings.Contains(path, "/watch") {
			return true
		}
	}
	return false
}

func extractYouTubeID(u *url.URL) string {
	if id := u.Query().Get("v"); isValidYTID(id) {
		return id
	}
	if m := ytIDRe.FindStringSubmatch(u.String()); len(m) > 1 && isValidYTID(m[1]) {
		return m[1]
	}
	if strings.EqualFold(u.Hostname(), "youtu.be") {
		id := strings.Trim(strings.TrimPrefix(u.Path, "/"), "/")
		if isValidYTID(id) {
			return id
		}
	}
	return ""
}

func isValidYTID(id string) bool {
	if len(id) != 11 {
		return false
	}
	for _, r := range id {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

func isYouTubeLoginWall(page string) bool {
	lower := strings.ToLower(page)
	return strings.Contains(lower, "sign in to confirm your age") || strings.Contains(lower, "this helps protect our community")
}

func extractPlayerResponse(page string) (gjson.Result, error) {
	for _, marker := range []string{"ytInitialPlayerResponse"} {
		res, err := extractor.ParseJSONFromHTML(page, marker)
		if err == nil && res.Exists() {
			return res, nil
		}
	}
	// Fallback: regex for the var assignment directly
	re := regexp.MustCompile(`(?s)ytInitialPlayerResponse\s*=\s*(\{.+?\});\s*(?:var|</script>)`)
	if m := re.FindStringSubmatch(page); len(m) > 1 {
		res := gjson.Parse(m[1])
		if res.Exists() {
			return res, nil
		}
	}
	return gjson.Result{}, fmt.Errorf("ytInitialPlayerResponse not found")
}

func buildYouTubeMediaInfo(player gjson.Result, videoID, watchURL string) *core.MediaInfo {
	details := player.Get("videoDetails")
	title := details.Get("title").String()
	if title == "" {
		title = videoID
	}
	info := &core.MediaInfo{
		ID:          videoID,
		Extractor:   "youtube",
		WebpageURL:  watchURL,
		Title:       title,
		Description: details.Get("shortDescription").String(),
		Uploader:    details.Get("author").String(),
	}
	if sec := details.Get("lengthSeconds").Int(); sec > 0 {
		info.Duration = time.Duration(sec) * time.Second
	}
	info.Formats = append(info.Formats, parseYTFormats(player.Get("streamingData.formats"))...)
	info.Formats = append(info.Formats, parseYTFormats(player.Get("streamingData.adaptiveFormats"))...)
	return info
}

func parseYTFormats(arr gjson.Result) []core.Format {
	if !arr.IsArray() {
		return nil
	}
	out := make([]core.Format, 0, len(arr.Array()))
	for _, it := range arr.Array() {
		f, ok := parseYTFormat(it)
		if ok {
			out = append(out, f)
		}
	}
	return out
}

func parseYTFormat(it gjson.Result) (core.Format, bool) {
	itag := it.Get("itag").String()
	if itag == "" {
		return core.Format{}, false
	}
	mimeType := it.Get("mimeType").String()
	ext, vcodec, acodec, mt := parseYTMime(mimeType)
	f := core.Format{
		ID:       itag,
		URL:      it.Get("url").String(),
		Protocol: core.ProtoHTTPS,
		Type:     mt,
		Ext:      ext,
		VCodec:   vcodec,
		ACodec:   acodec,
		Width:    int(it.Get("width").Int()),
		Height:   int(it.Get("height").Int()),
		FPS:      it.Get("fps").Float(),
		VBitrate: int(it.Get("bitrate").Int() / 1000),
		ABitrate: int(it.Get("bitrate").Int() / 1000),
		Note:     it.Get("qualityLabel").String(),
	}
	if mt == core.MediaAudioOnly {
		f.VBitrate = 0
		f.Width, f.Height = 0, 0
		f.FPS = 0
		f.VCodec = "none"
		if acodec == "" {
			f.ACodec = "unknown"
		}
	} else if mt == core.MediaVideoOnly {
		f.ABitrate = 0
		f.ACodec = "none"
		if vcodec == "" {
			f.VCodec = "unknown"
		}
	}
	if f.URL == "" {
		f.URL = "cipher://" + itag // placeholder; resolved later
		f.Headers = map[string]string{"_yt_cipher": it.Get("signatureCipher").String()}
		if it.Get("signatureCipher").String() == "" {
			f.Headers["_yt_cipher"] = it.Get("cipher").String()
		}
	}
	return f, true
}

func parseYTMime(mimeType string) (ext, vcodec, acodec string, mt core.MediaType) {
	mt = core.MediaVideoAudio
	ext = "mp4"
	lower := strings.ToLower(mimeType)
	if strings.HasPrefix(lower, "audio/") {
		mt = core.MediaAudioOnly
		if strings.Contains(lower, "webm") {
			ext = "webm"
		} else {
			ext = "m4a"
		}
	} else if strings.Contains(lower, "webm") {
		ext = "webm"
	}
	if i := strings.Index(mimeType, "codecs=\""); i >= 0 {
		rest := mimeType[i+len("codecs=\""):]
		if j := strings.Index(rest, "\""); j >= 0 {
			codecs := strings.Split(rest[:j], ",")
			for _, c := range codecs {
				c = strings.TrimSpace(c)
				if c == "" {
					continue
				}
				if isAudioCodec(c) {
					if acodec == "" {
						acodec = c
					}
				} else {
					if vcodec == "" {
						vcodec = c
					}
				}
			}
		}
	}
	if mt != core.MediaAudioOnly {
		if vcodec != "" && acodec == "" {
			mt = core.MediaVideoOnly
		} else if vcodec == "" && acodec != "" {
			mt = core.MediaAudioOnly
		}
	}
	return ext, vcodec, acodec, mt
}

func isAudioCodec(c string) bool {
	c = strings.ToLower(c)
	return strings.HasPrefix(c, "mp4a") || strings.HasPrefix(c, "opus") || strings.HasPrefix(c, "vorbis") || strings.HasPrefix(c, "aac")
}

func (e *youtubeExtractor) resolveSignatures(ctx context.Context, page, pageURL string, info *core.MediaInfo, deps *extractor.Deps) error {
	var needsSig bool
	for i := range info.Formats {
		if strings.HasPrefix(info.Formats[i].URL, "cipher://") {
			needsSig = true
			break
		}
	}
	if !needsSig {
		return nil
	}
	jsURL := extractPlayerJSURL(page, pageURL)
	if jsURL == "" {
		return fmt.Errorf("player js url not found")
	}
	playerJS, err := deps.HTTP.GetString(ctx, jsURL, httpx.WithHeader("User-Agent", ytDesktopUA))
	if err != nil {
		return err
	}
	rt := deps.JS
	if rt == nil {
		rt = jsrt.New()
	}
	for i := range info.Formats {
		f := &info.Formats[i]
		if !strings.HasPrefix(f.URL, "cipher://") {
			continue
		}
		cipher := ""
		if f.Headers != nil {
			cipher = f.Headers["_yt_cipher"]
			delete(f.Headers, "_yt_cipher")
		}
		if cipher == "" {
			continue
		}
		s, sp, streamURL, err := parseSignatureCipher(cipher)
		if err != nil {
			depsLog(deps).Debug("youtube: bad cipher", "itag", f.ID, "err", err)
			continue
		}
		sig, err := decipherSignature(rt, playerJS, s)
		if err != nil {
			depsLog(deps).Debug("youtube: decipher failed", "itag", f.ID, "err", err)
			continue
		}
		finalURL, err := applySignature(streamURL, sp, sig)
		if err != nil {
			continue
		}
		f.URL = finalURL
	}
	// Drop formats that still have unresolved cipher placeholders
	kept := info.Formats[:0]
	for _, f := range info.Formats {
		if strings.HasPrefix(f.URL, "cipher://") {
			continue
		}
		kept = append(kept, f)
	}
	info.Formats = kept
	return nil
}

func isLoopbackHost(host string) bool {
	host = strings.ToLower(host)
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

func hasCipherOnlyFormats(player gjson.Result) bool {
	for _, key := range []string{"streamingData.formats", "streamingData.adaptiveFormats"} {
		arr := player.Get(key)
		if !arr.IsArray() {
			continue
		}
		for _, it := range arr.Array() {
			if it.Get("url").String() == "" && (it.Get("signatureCipher").String() != "" || it.Get("cipher").String() != "") {
				return true
			}
		}
	}
	return false
}

// hasSABROnlyFormats reports when YouTube returned server-side ABR descriptors
// (itags with initRange/indexRange but no url, signatureCipher, or cipher that
// this extractor can resolve). Those require the innertube streaming path, which
// is not implemented yet.
func hasSABROnlyFormats(player gjson.Result) bool {
	for _, key := range []string{"streamingData.formats", "streamingData.adaptiveFormats"} {
		arr := player.Get(key)
		if !arr.IsArray() {
			continue
		}
		for _, it := range arr.Array() {
			isSABR := it.Get("initRange").Exists() || it.Get("indexRange").Exists()
			resolvable := it.Get("url").String() != "" || it.Get("signatureCipher").String() != "" ||
				it.Get("cipher").String() != ""
			if isSABR && !resolvable {
				return true
			}
		}
	}
	return false
}

func depsLog(deps *extractor.Deps) *slog.Logger {
	if deps != nil && deps.Log != nil {
		return deps.Log
	}
	return slog.Default()
}
