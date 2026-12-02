// Parsing of the minimal TOML subset used by mdl config files.
package config

import (
	"fmt"
	"strconv"
	"strings"
)

type valueKind uint8

const (
	kindString valueKind = iota
	kindBool
	kindInt
	kindFloat
	kindStrings
	kindMap
)

type value struct {
	kind    valueKind
	str     string
	strs    []string
	boolean bool
	integer int64
	float   float64
	maps    map[string]map[string]any
}

type sectionKind uint8

const (
	sectionRoot sectionKind = iota
	sectionPaths
	sectionExtractor
)

type section struct {
	kind sectionKind
	name string
}

type document struct {
	source     string
	values     map[string]value
	paths      map[string]value
	extractors map[string]map[string]value
}

func newDocument() *document {
	return &document{
		values:     make(map[string]value),
		paths:      make(map[string]value),
		extractors: make(map[string]map[string]value),
	}
}

func parseDocument(data []byte, lookup func(string) (string, bool)) (*document, error) {
	doc := newDocument()
	current := section{kind: sectionRoot}
	for number, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = stripInlineComment(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") {
			parsed, err := parseSection(line)
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", number+1, err)
			}
			current = parsed
			continue
		}
		key, rawValue, err := splitKeyValue(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", number+1, err)
		}
		parsed, err := parseValue(rawValue, lookup)
		if err != nil {
			return nil, fmt.Errorf("line %d, key %s: %w", number+1, key, err)
		}
		if err := addToSection(doc, current, key, parsed); err != nil {
			return nil, fmt.Errorf("line %d: %w", number+1, err)
		}
	}
	return doc, nil
}

func parseSection(line string) (section, error) {
	if !strings.HasSuffix(line, "]") {
		return section{}, fmt.Errorf("invalid table header %q", line)
	}
	body := strings.TrimSpace(line[1 : len(line)-1])
	if body == "paths" {
		return section{kind: sectionPaths}, nil
	}
	parts := strings.Split(body, ".")
	if len(parts) != 2 || strings.TrimSpace(parts[0]) != "extractor" {
		return section{}, fmt.Errorf("invalid table header %q", line)
	}
	name := strings.TrimSpace(parts[1])
	if name == "" || strings.ContainsAny(name, " \t\"'[]") {
		return section{}, fmt.Errorf("invalid table header %q", line)
	}
	return section{kind: sectionExtractor, name: name}, nil
}

func addToSection(doc *document, current section, key string, parsed value) error {
	switch current.kind {
	case sectionPaths:
		doc.paths[key] = parsed
	case sectionExtractor:
		if doc.extractors[current.name] == nil {
			doc.extractors[current.name] = make(map[string]value)
		}
		doc.extractors[current.name][key] = parsed
	default:
		doc.values[key] = parsed
	}
	return nil
}

func splitKeyValue(line string) (string, string, error) {
	separator := strings.IndexByte(line, '=')
	if separator < 0 {
		return "", "", fmt.Errorf("invalid line %q: expected key = value", line)
	}
	key := strings.TrimSpace(line[:separator])
	if key == "" || strings.ContainsAny(key, " \t\"'[]") {
		return "", "", fmt.Errorf("invalid key %q", key)
	}
	return key, strings.TrimSpace(line[separator+1:]), nil
}

func stripInlineComment(line string) string {
	var quote byte
	for i := 0; i < len(line); i++ {
		char := line[i]
		if quote != 0 {
			if char == '\\' && quote == '"' {
				i++
				continue
			}
			if char == quote {
				quote = 0
			}
			continue
		}
		switch char {
		case '"', '\'':
			quote = char
		case '#':
			return strings.TrimSpace(line[:i])
		}
	}
	return strings.TrimSpace(line)
}

func parseValue(raw string, lookup func(string) (string, bool)) (value, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return value{}, fmt.Errorf("missing value")
	}
	if raw[0] == '[' {
		return parseArray(raw, lookup)
	}
	if raw[0] == '"' || raw[0] == '\'' {
		text, err := parseString(raw)
		if err != nil {
			return value{}, err
		}
		return stringValue(expand(text, lookup)), nil
	}
	switch raw {
	case "true":
		return boolValue(true), nil
	case "false":
		return boolValue(false), nil
	}
	if integer, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return intValue(integer), nil
	}
	if number, err := strconv.ParseFloat(raw, 64); err == nil {
		return floatValue(number), nil
	}
	return value{}, fmt.Errorf("invalid unquoted value %q: use a quoted string, bool, int, float, or array", raw)
}

func parseEnvValue(raw string, lookup func(string) (string, bool)) (value, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return stringValue(""), nil
	}
	if raw[0] == '[' || raw[0] == '"' || raw[0] == '\'' {
		return parseValue(raw, lookup)
	}
	switch raw {
	case "true", "false":
		return parseValue(raw, lookup)
	}
	if _, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return parseValue(raw, lookup)
	}
	if _, err := strconv.ParseFloat(raw, 64); err == nil {
		return parseValue(raw, lookup)
	}
	return stringValue(expand(raw, lookup)), nil
}

func parseString(raw string) (string, error) {
	quote := raw[0]
	var text strings.Builder
	for i := 1; i < len(raw); i++ {
		char := raw[i]
		if char == quote {
			if i != len(raw)-1 {
				return "", fmt.Errorf("unexpected characters after string")
			}
			return text.String(), nil
		}
		if quote == '\'' {
			text.WriteByte(char)
			continue
		}
		if char == '\\' {
			i++
			if i >= len(raw) {
				return "", fmt.Errorf("unterminated string")
			}
			switch raw[i] {
			case '"':
				text.WriteByte('"')
			case '\\':
				text.WriteByte('\\')
			case 'n':
				text.WriteByte('\n')
			case 'r':
				text.WriteByte('\r')
			case 't':
				text.WriteByte('\t')
			default:
				return "", fmt.Errorf("invalid escape sequence \\%c", raw[i])
			}
			continue
		}
		text.WriteByte(char)
	}
	return "", fmt.Errorf("unterminated string")
}

func parseArray(raw string, lookup func(string) (string, bool)) (value, error) {
	if !strings.HasSuffix(raw, "]") {
		return value{}, fmt.Errorf("unterminated array")
	}
	inner := strings.TrimSpace(raw[1 : len(raw)-1])
	if inner == "" {
		return stringSliceValue(nil), nil
	}
	parts, err := splitArrayItems(inner)
	if err != nil {
		return value{}, err
	}
	items := make([]string, 0, len(parts))
	for i, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" && i == len(parts)-1 {
			break
		}
		parsed, err := parseValue(trimmed, lookup)
		if err != nil {
			return value{}, err
		}
		if parsed.kind != kindString {
			return value{}, fmt.Errorf("array must contain only strings")
		}
		items = append(items, parsed.str)
	}
	return stringSliceValue(items), nil
}

func splitArrayItems(inner string) ([]string, error) {
	var parts []string
	var quote byte
	start := 0
	for i := 0; i < len(inner); i++ {
		char := inner[i]
		if quote != 0 {
			if char == '\\' && quote == '"' {
				i++
				continue
			}
			if char == quote {
				quote = 0
			}
			continue
		}
		switch char {
		case '"', '\'':
			quote = char
		case ',':
			parts = append(parts, inner[start:i])
			start = i + 1
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("unterminated string in array")
	}
	return append(parts, inner[start:]), nil
}

func expand(raw string, lookup func(string) (string, bool)) string {
	if raw == "" {
		return ""
	}
	var text strings.Builder
	for i := 0; i < len(raw); {
		if raw[i] == '~' && (i+1 == len(raw) || raw[i+1] == '/' || raw[i+1] == '\\') {
			text.WriteString(homeDir(lookup))
			i++
			continue
		}
		if raw[i] == '$' {
			if end, name, ok := variableAt(raw, i); ok {
				if value, found := lookup(name); found {
					text.WriteString(value)
				}
				i = end
				continue
			}
		}
		text.WriteByte(raw[i])
		i++
	}
	return text.String()
}

func variableAt(raw string, start int) (int, string, bool) {
	if start+1 >= len(raw) {
		return 0, "", false
	}
	if raw[start+1] == '{' {
		relative := strings.IndexByte(raw[start+2:], '}')
		if relative < 0 {
			return 0, "", false
		}
		end := start + 2 + relative
		return end + 1, raw[start+2 : end], true
	}
	end := start + 1
	for end < len(raw) && isVariableChar(raw[end]) {
		end++
	}
	return end, raw[start+1 : end], end > start+1
}

func isVariableChar(char byte) bool {
	return char == '_' || char >= '0' && char <= '9' || char >= 'A' && char <= 'Z' || char >= 'a' && char <= 'z'
}

func homeDir(lookup func(string) (string, bool)) string {
	for _, name := range []string{"HOME", "USERPROFILE"} {
		if value, ok := lookup(name); ok && value != "" {
			return value
		}
	}
	return ""
}

func stringValue(text string) value {
	return value{kind: kindString, str: text}
}

func boolValue(flag bool) value {
	return value{kind: kindBool, boolean: flag}
}

func intValue(integer int64) value {
	return value{kind: kindInt, integer: integer}
}

func floatValue(number float64) value {
	return value{kind: kindFloat, float: number}
}

func stringSliceValue(items []string) value {
	return value{kind: kindStrings, strs: items}
}

func mapValue(entries map[string]map[string]any) value {
	return value{kind: kindMap, maps: entries}
}

func (v value) asAny() any {
	switch v.kind {
	case kindString:
		return v.str
	case kindBool:
		return v.boolean
	case kindInt:
		return int(v.integer)
	case kindFloat:
		return v.float
	case kindStrings:
		return append([]string(nil), v.strs...)
	case kindMap:
		return v.maps
	default:
		return nil
	}
}
