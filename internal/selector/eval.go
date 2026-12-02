package selector

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"mdl/internal/core"
)

// Selection is a list of independent groups; each group holds one format to
// download as-is or several formats to merge.
type Selection struct {
	Groups [][]core.Format
}

// Select applies expr to info and returns the first successful alternative.
func Select(info *core.MediaInfo, expression, sortKeys string) (Selection, error) {
	if info == nil {
		return Selection{}, fmt.Errorf("%w: nil media info", core.ErrNoFormats)
	}
	expr, err := Parse(expression)
	if err != nil {
		return Selection{}, fmt.Errorf("parse format %q: %w", expression, err)
	}
	formats := append([]core.Format(nil), info.Formats...)
	formats = applySort(formats, sortKeys)
	var all [][]core.Format
	for _, alt := range expr.Alternatives {
		groups, ok := evalAlt(formats, alt, sortKeys)
		if !ok {
			return Selection{}, fmt.Errorf("%w for %s (%d formats available; use -F to list)", core.ErrNoFormats, info.ID, len(formats))
		}
		all = append(all, groups...)
	}
	return Selection{Groups: all}, nil
}

func evalAlt(formats []core.Format, alt Alt, sortKeys string) ([][]core.Format, bool) {
	for _, merge := range alt.Fallbacks {
		chosen, ok := evalMerge(formats, merge, sortKeys)
		if ok {
			return [][]core.Format{chosen}, true
		}
	}
	return nil, false
}

func evalMerge(formats []core.Format, merge Merge, sortKeys string) ([]core.Format, bool) {
	var chosen []core.Format
	for _, term := range merge.Terms {
		if term.Nested != nil {
			nested, ok := evalAlt(formats, (*term.Nested).Alternatives[0], sortKeys)
			if !ok || len(nested) == 0 {
				return nil, false
			}
			chosen = append(chosen, nested[0]...)
			continue
		}
		candidates := filterFormats(formats, term)
		if len(candidates) == 0 {
			return nil, false
		}
		if strings.HasPrefix(term.Selector, "w") && term.Selector != "worst" {
			chosen = append(chosen, candidates[len(candidates)-1])
			continue
		}
		chosen = append(chosen, candidates[0])
	}
	return dedupe(chosen), true
}

func dedupe(formats []core.Format) []core.Format {
	seen := make(map[string]bool, len(formats))
	result := make([]core.Format, 0, len(formats))
	for _, f := range formats {
		if seen[f.ID] {
			continue
		}
		seen[f.ID] = true
		result = append(result, f)
	}
	return result
}

func filterFormats(formats []core.Format, term Term) []core.Format {
	var matches []core.Format
	for _, f := range formats {
		if !selectorMatches(f, term.Selector) {
			continue
		}
		if filtersMatch(f, term.Filters) {
			matches = append(matches, f)
		}
	}
	return matches
}

func selectorMatches(f core.Format, selector string) bool {
	switch selector {
	case "best", "b":
		return f.Type == core.MediaVideoAudio
	case "worst", "w":
		return f.Type == core.MediaVideoAudio
	case "bv":
		return f.Type == core.MediaVideoOnly
	case "wv":
		return f.Type == core.MediaVideoOnly
	case "bv*":
		return f.HasVideo()
	case "wv*":
		return f.HasVideo()
	case "ba":
		return f.Type == core.MediaAudioOnly
	case "wa":
		return f.Type == core.MediaAudioOnly
	case "ba*":
		return f.HasAudio()
	case "wa*":
		return f.HasAudio()
	default:
		return f.ID == selector
	}
}

func filtersMatch(f core.Format, filters []Filter) bool {
	for _, filter := range filters {
		if !filterMatch(f, filter) {
			return false
		}
	}
	return true
}

func filterMatch(f core.Format, filter Filter) bool {
	value := fieldValue(f, filter.Field)
	if value == "" && !filter.Optional {
		if isNumericOp(filter.Op) {
			return false
		}
	}
	result := compare(value, filter.Op, filter.Value)
	if result && value == "" && filter.Optional && isNumericOp(filter.Op) {
		return true
	}
	if filter.Negate {
		return !result
	}
	return result
}

func isNumericOp(op string) bool {
	return op == "<" || op == "<=" || op == ">" || op == ">="
}

func fieldValue(f core.Format, field string) string {
	switch field {
	case "height":
		return strconv.Itoa(f.Height)
	case "width":
		return strconv.Itoa(f.Width)
	case "fps":
		return strconv.FormatFloat(f.FPS, 'f', -1, 64)
	case "tbr":
		return strconv.Itoa(f.TBitrate)
	case "vbr":
		return strconv.Itoa(f.VBitrate)
	case "abr":
		return strconv.Itoa(f.ABitrate)
	case "asr":
		return strconv.Itoa(f.SampleRate)
	case "filesize":
		return strconv.FormatInt(f.Filesize+f.FilesizeApprox, 10)
	case "ext":
		return f.Ext
	case "vcodec":
		return f.VCodec
	case "acodec":
		return f.ACodec
	case "protocol":
		return string(f.Protocol)
	case "format_id":
		return f.ID
	case "format_note":
		return f.Note
	case "language":
		return f.Language
	default:
		return ""
	}
}

func compare(value, op, want string) bool {
	switch op {
	case "=", "==":
		return value == want
	case "!=":
		return value != want
	case "*=":
		return strings.Contains(value, want)
	case "^=":
		return strings.HasPrefix(value, want)
	case "$=":
		return strings.HasSuffix(value, want)
	case "~=":
		re, err := regexp.Compile(want)
		return err == nil && re.MatchString(value)
	case "<", "<=", ">", ">=":
		left, errLeft := strconv.ParseFloat(value, 64)
		right, errRight := parseSize(want)
		if errLeft != nil || errRight != nil {
			return false
		}
		switch op {
		case "<":
			return left < right
		case "<=":
			return left <= right
		case ">":
			return left > right
		default:
			return left >= right
		}
	default:
		return false
	}
}

func parseSize(value string) (float64, error) {
	if len(value) == 0 {
		return 0, fmt.Errorf("empty size")
	}
	multiplier := 1.0
	switch value[len(value)-1] {
	case 'K', 'k':
		multiplier, value = 1<<10, value[:len(value)-1]
	case 'M', 'm':
		multiplier, value = 1<<20, value[:len(value)-1]
	case 'G', 'g':
		multiplier, value = 1<<30, value[:len(value)-1]
	}
	number, err := strconv.ParseFloat(value, 64)
	return number * multiplier, err
}
