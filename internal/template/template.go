// Package template renders output filenames and sanitizes their components.
package template

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"mdl/internal/core"
)

var fieldRe = regexp.MustCompile(`%\(([^)]+)\)([#0+\- ]?[0-9]*(?:\.[0-9]+)?[sd])`)

// Render expands %(field)spec placeholders in tmpl using fields.
// Unknown fields return an error; %% produces a literal percent sign.
func Render(tmpl string, fields map[string]any) (string, error) {
	const sentinel = "\x01MDLPERCENT\x01"
	prepared := strings.ReplaceAll(tmpl, "%%", sentinel)
	var renderErr error
	result := fieldRe.ReplaceAllStringFunc(prepared, func(match string) string {
		parts := fieldRe.FindStringSubmatch(match)
		name, spec := parts[1], parts[2]
		layout := ""
		fallback := ""
		if before, after, ok := strings.Cut(name, "|"); ok {
			name, fallback = before, after
		}
		if before, after, ok := strings.Cut(name, ">"); ok {
			name, layout = before, after
		}
		value, ok := fields[name]
		if !ok || value == nil || value == "" {
			if fallback != "" {
				value = fallback
			} else if renderErr == nil {
				renderErr = fmt.Errorf("unknown template field %q", name)
				return ""
			}
		}
		if layout != "" {
			date, err := time.Parse("20060102", fmt.Sprint(value))
			if err != nil {
				if renderErr == nil {
					renderErr = fmt.Errorf("invalid date %q for field %q: %w", value, name, err)
				}
				return ""
			}
			return date.Format(strftimeToGo(layout))
		}
		if strings.HasSuffix(spec, "d") {
			number, err := toInt(value)
			if err != nil && renderErr == nil {
				renderErr = fmt.Errorf("field %q is not numeric: %w", name, err)
				return ""
			}
			return fmt.Sprintf("%"+spec, number)
		}
		text := fmt.Sprint(value)
		if dot := strings.IndexByte(spec, '.'); dot >= 0 {
			width := spec[dot+1 : len(spec)-1]
			if max, err := strconv.Atoi(width); err == nil && utf8.RuneCountInString(text) > max {
				runes := []rune(text)
				text = string(runes[:max])
			}
		}
		return text
	})
	if renderErr != nil {
		return "", renderErr
	}
	return strings.ReplaceAll(result, sentinel, "%"), nil
}

func strftimeToGo(layout string) string {
	replacer := strings.NewReplacer(
		"%Y", "2006", "%m", "01", "%d", "02", "%H", "15", "%M", "04", "%S", "05",
	)
	return replacer.Replace(layout)
}

func toInt(value any) (int64, error) {
	switch v := value.(type) {
	case int:
		return int64(v), nil
	case int64:
		return v, nil
	case float64:
		return int64(v), nil
	default:
		return strconv.ParseInt(fmt.Sprint(value), 10, 64)
	}
}

// SanitizeOptions controls filename sanitization.
type SanitizeOptions struct {
	Windows   bool
	ASCIIOnly bool
	MaxBytes  int
}

// SanitizeFilename makes one filename component safe on all target platforms.
// Literal path separators supplied by a template are preserved; separators
// inside field values must be replaced by the caller before rendering.
func SanitizeFilename(name string, opts SanitizeOptions) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r == '/' || r == '\\':
			b.WriteRune('_')
		case r < 0x20 || r == 0x7f:
			if unicode.IsSpace(r) {
				b.WriteByte(' ')
			}
		case opts.Windows && strings.ContainsRune(`<>:|"?*`, r):
			b.WriteRune('_')
		case opts.ASCIIOnly && r > 0x7f:
			b.WriteRune('_')
		case unicode.IsSpace(r) && opts.ASCIIOnly:
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	result := strings.TrimRight(b.String(), " .")
	if opts.ASCIIOnly {
		for strings.Contains(result, "__") {
			result = strings.ReplaceAll(result, "__", "_")
		}
	}
	base := result
	ext := ""
	if dot := strings.LastIndex(result, "."); dot > 0 && dot < len(result)-1 {
		base, ext = result[:dot], result[dot:]
	}
	upper := strings.ToUpper(base)
	for _, reserved := range []string{"CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9"} {
		if upper == reserved {
			base = "_" + base
			break
		}
	}
	result = base + ext
	limit := opts.MaxBytes
	if limit <= 0 {
		return result
	}
	for len(result) > limit && len(ext)+1 < limit {
		base = string([]rune(base)[:len([]rune(base))-1])
		result = base + ext
	}
	if len(result) > limit {
		result = string([]rune(result)[:limit])
	}
	return result
}

// Fields builds the template field map from a media item and chosen format.
func Fields(info *core.MediaInfo, f *core.Format) map[string]any {
	fields := map[string]any{
		"id": info.ID, "title": info.Title, "ext": "mp4", "extractor": info.Extractor,
		"uploader": info.Uploader, "uploader_id": info.UploaderID, "upload_date": info.UploadDate,
		"duration": int64(info.Duration / time.Second), "webpage_url": info.WebpageURL,
	}
	if f != nil {
		fields["format_id"] = f.ID
		fields["ext"] = f.Ext
		fields["width"] = f.Width
		fields["height"] = f.Height
		fields["fps"] = f.FPS
		fields["vcodec"] = f.VCodec
		fields["acodec"] = f.ACodec
	}
	for key, value := range info.Extra {
		fields["extra."+key] = value
	}
	return fields
}
