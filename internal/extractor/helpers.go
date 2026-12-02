// Package extractor helpers: pure parsing functions shared by site extractors.
package extractor

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/PuerkitoBio/goquery"
	"github.com/tidwall/gjson"
)

// SearchRegex returns capture group group of the first match of pattern in text.
func SearchRegex(pattern, text string, group int) (string, bool) {
	re, err := regexp.Compile(pattern)
	if err != nil || group < 0 {
		return "", false
	}
	match := re.FindStringSubmatch(text)
	if match == nil || group >= len(match) {
		return "", false
	}
	return match[group], true
}

// ParseJSONFromHTML finds startMarker and scans the balanced JSON object that
// follows it. It respects quoted strings and escapes instead of using regex.
func ParseJSONFromHTML(source, startMarker string) (gjson.Result, error) {
	index := strings.Index(source, startMarker)
	if index < 0 {
		return gjson.Result{}, fmt.Errorf("marker %q not found", startMarker)
	}
	index += len(startMarker)
	for index < len(source) && unicode.IsSpace(rune(source[index])) {
		index++
	}
	if index >= len(source) || source[index] != '{' {
		return gjson.Result{}, fmt.Errorf("no JSON object after marker %q", startMarker)
	}
	end, err := matchingBrace(source, index)
	if err != nil {
		return gjson.Result{}, err
	}
	raw := source[index : end+1]
	if !gjson.Valid(raw) {
		return gjson.Result{}, fmt.Errorf("invalid JSON after marker %q", startMarker)
	}
	return gjson.Parse(raw), nil
}

func matchingBrace(source string, start int) (int, error) {
	depth, inString, escaped := 0, false, false
	for i := start; i < len(source); i++ {
		ch := source[i]
		if inString {
			switch {
			case escaped:
				escaped = false
			case ch == '\\':
				escaped = true
			case ch == '"':
				inString = false
			}
			continue
		}
		switch ch {
		case '"':
			inString = true
		case '{', '[':
			depth++
		case '}', ']':
			depth--
			if depth == 0 {
				return i, nil
			}
		}
	}
	return 0, fmt.Errorf("unbalanced JSON starting at offset %d", start)
}

// OGMeta returns the content of a meta tag with the given property or name.
func OGMeta(doc *goquery.Document, prop string) string {
	var value string
	doc.Find("meta").EachWithBreak(func(_ int, node *goquery.Selection) bool {
		if node.AttrOr("property", "") == prop || node.AttrOr("name", "") == prop {
			value = node.AttrOr("content", "")
			return false
		}
		return true
	})
	return value
}

// AbsURL resolves ref against base and returns the absolute URL.
func AbsURL(base, ref string) string {
	baseURL, err := url.Parse(base)
	if err != nil {
		return ref
	}
	refURL, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	return baseURL.ResolveReference(refURL).String()
}

// CleanHTMLText decodes entities and collapses whitespace.
func CleanHTMLText(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(s)), " ")
}

var (
	isoDurationRe = regexp.MustCompile(`^PT(?:(\d+)H)?(?:(\d+)M)?(?:(\d+(?:\.\d+)?)S)?$`)
	colonTimeRe   = regexp.MustCompile(`^(\d+):(\d{1,2})(?::(\d{1,2}))?(?:\.(\d+))?$`)
)

// ParseDuration accepts "1:23:45", "PT1H23M45S" and plain seconds.
func ParseDuration(s string) time.Duration {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if m := colonTimeRe.FindStringSubmatch(s); m != nil {
		hours, minutes, seconds := 0, 0, 0
		if m[3] == "" {
			minutes, _ = strconv.Atoi(m[1])
			seconds, _ = strconv.Atoi(m[2])
		} else {
			hours, _ = strconv.Atoi(m[1])
			minutes, _ = strconv.Atoi(m[2])
			seconds, _ = strconv.Atoi(m[3])
		}
		fraction, _ := strconv.ParseFloat("0."+m[4], 64)
		return time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute +
			time.Duration(seconds)*time.Second + time.Duration(fraction*float64(time.Second))
	}
	if m := isoDurationRe.FindStringSubmatch(s); m != nil {
		hours, _ := strconv.Atoi(m[1])
		minutes, _ := strconv.Atoi(m[2])
		seconds, _ := strconv.ParseFloat(m[3], 64)
		return time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute +
			time.Duration(seconds*float64(time.Second))
	}
	if seconds, err := strconv.ParseFloat(s, 64); err == nil {
		return time.Duration(seconds * float64(time.Second))
	}
	return 0
}

var dateLayouts = []string{
	"2006-01-02", "Jan 2, 2006", "20060102", time.RFC3339, "2006-01-02T15:04Z07:00", "2006/01/02",
	"2 January 2006", "January 2, 2006",
}

// ParseDate converts common date formats to YYYYMMDD; invalid input returns "".
func ParseDate(s string) string {
	s = strings.TrimSpace(s)
	if digits := regexp.MustCompile(`^\d{8}$`); digits.MatchString(s) {
		return s
	}
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("20060102")
		}
	}
	return ""
}

var sizeRe = regexp.MustCompile(`(?i)^\s*(\d+(?:\.\d+)?)\s*([kmgtp]?i?b?)?\s*$`)

// SizeFromString parses human-readable sizes such as "12.3 MB" into bytes.
func SizeFromString(s string) int64 {
	m := sizeRe.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	value, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0
	}
	unit := strings.ToUpper(m[2])
	unit = strings.TrimSuffix(unit, "B")
	powers := map[string]int{"": 0, "K": 1, "KI": 1, "M": 2, "MI": 2, "G": 3, "GI": 3, "T": 4, "TI": 4, "P": 5, "PI": 5}
	power, ok := powers[unit]
	if !ok {
		return 0
	}
	multiplier := float64(1)
	for i := 0; i < power; i++ {
		multiplier *= 1024
	}
	return int64(value * multiplier)
}

// UnescapeJSONString decodes a JS/JSON string fragment containing backslash
// escapes such as \/ and \u0025 into its literal text.
func UnescapeJSONString(s string) string {
	unescaped, err := strconv.Unquote(`"` + strings.ReplaceAll(s, `\/`, `/`) + `"`)
	if err != nil {
		return s
	}
	return unescaped
}
