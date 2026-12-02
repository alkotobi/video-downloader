// Package extractors: the generic HTML fallback handles pages with embedded media.
package extractors

import (
	"context"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/tidwall/gjson"

	"mdl/internal/core"
	"mdl/internal/extractor"
)

var embeddedMediaRe = regexp.MustCompile(`https?://[^"'<>\s]+?\.(?:m3u8|mpd|mp4|webm|m4a|mp3)(?:\?[^"'<>\s]*)?`)

type genericHTML struct{}

func init() { extractor.Register(&genericHTML{}) }

// Name returns the registry key for the last-resort HTML extractor.
func (*genericHTML) Name() string { return "generic_html" }

// Match reports whether u is an HTTP(S) page that the fallback may inspect.
func (*genericHTML) Match(u *url.URL) bool {
	return u != nil && (u.Scheme == "http" || u.Scheme == "https")
}

// Extract fetches rawURL and looks for embedded media in JSON-LD, OpenGraph,
// Twitter cards, video elements, and plain URLs in the page source.
func (*genericHTML) Extract(ctx context.Context, rawURL string, deps *extractor.Deps) (*core.Result, error) {
	if deps == nil || deps.HTTP == nil {
		return nil, &core.ExtractorError{Extractor: "generic_html", URL: rawURL, Err: fmt.Errorf("missing HTTP dependency")}
	}
	body, err := deps.HTTP.GetString(ctx, rawURL)
	if err != nil {
		return nil, &core.ExtractorError{Extractor: "generic_html", URL: rawURL, Err: err}
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		return nil, &core.ExtractorError{Extractor: "generic_html", URL: rawURL, Err: err}
	}
	title := extractor.OGMeta(doc, "og:title")
	if title == "" {
		title = doc.Find("title").First().Text()
	}
	candidates := collectMediaURLs(rawURL, body, doc)
	if len(candidates) == 0 {
		return nil, &core.ExtractorError{Extractor: "generic_html", URL: rawURL, Err: core.ErrNotFound, Expected: true}
	}
	info := &core.MediaInfo{
		ID:         mediaIDFromURL(rawURL),
		Extractor:  "generic_html",
		WebpageURL: rawURL,
		Title:      strings.TrimSpace(title),
	}
	seen := make(map[string]bool)
	for _, candidate := range candidates {
		if seen[candidate] {
			continue
		}
		seen[candidate] = true
		u, err := url.Parse(candidate)
		if err != nil || u.Scheme != "http" && u.Scheme != "https" {
			continue
		}
		ext := strings.TrimPrefix(strings.ToLower(path.Ext(u.Path)), ".")
		if ext == "" {
			ext = "mp4"
		}
		info.Formats = append(info.Formats, core.Format{
			ID:       fmt.Sprintf("f%d", len(info.Formats)+1),
			URL:      candidate,
			Protocol: protocolForExt(ext),
			Type:     core.MediaVideoAudio,
			Ext:      ext,
			Headers:  map[string]string{"Referer": rawURL},
		})
	}
	if info.Title == "" {
		info.Title = info.ID
	}
	if err := info.Validate(); err != nil {
		return nil, &core.ExtractorError{Extractor: "generic_html", URL: rawURL, Err: err}
	}
	return &core.Result{Single: info}, nil
}

func collectMediaURLs(base, body string, doc *goquery.Document) []string {
	var urls []string
	doc.Find(`script[type="application/ld+json"]`).Each(func(_ int, node *goquery.Selection) {
		data := gjson.Parse(node.Text())
		visitJSONLD(data, &urls)
	})
	for _, prop := range []string{"og:video:url", "og:video:secure_url", "og:video", "twitter:player:stream"} {
		if value := extractor.OGMeta(doc, prop); value != "" {
			urls = append(urls, value)
		}
	}
	doc.Find("video[src], source[src], meta[itemprop=contentUrl]").Each(func(_ int, node *goquery.Selection) {
		if value := node.AttrOr("src", node.AttrOr("content", "")); value != "" {
			urls = append(urls, value)
		}
	})
	for _, match := range embeddedMediaRe.FindAllString(body, -1) {
		urls = append(urls, match)
	}
	for i := range urls {
		urls[i] = extractor.AbsURL(base, urls[i])
	}
	return urls
}

func visitJSONLD(data gjson.Result, out *[]string) {
	if data.IsArray() {
		for _, item := range data.Array() {
			visitJSONLD(item, out)
		}
		return
	}
	if typ := data.Get("@type").String(); typ == "VideoObject" {
		for _, key := range []string{"contentUrl", "embedUrl"} {
			if value := data.Get(key).String(); value != "" {
				*out = append(*out, value)
			}
		}
	}
	if graph := data.Get("@graph"); graph.Exists() {
		visitJSONLD(graph, out)
	}
}

func mediaIDFromURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "generic"
	}
	name := path.Base(u.Path)
	if name == "" || name == "/" {
		return u.Host
	}
	if dot := strings.LastIndex(name, "."); dot > 0 {
		name = name[:dot]
	}
	return name
}
