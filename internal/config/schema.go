// Reflection-based mapping from config keys to core.Options fields.
package config

import (
	"reflect"
	"sort"
	"strings"
	"unicode"
)

type fieldIndex []int

var extraFields = map[string]string{
	"add_header": "AddHeaders",
	"datebefore": "DateBefore",
	"dateafter":  "DateAfter",
}

func optionFieldIndexes(optionsType reflect.Type) map[string]fieldIndex {
	fields := make(map[string]fieldIndex, optionsType.NumField())
	for i := 0; i < optionsType.NumField(); i++ {
		field := optionsType.Field(i)
		fields[snakeFieldName(field.Name)] = fieldIndex(field.Index)
	}
	for key, name := range extraFields {
		if field, ok := optionsType.FieldByName(name); ok {
			fields[key] = fieldIndex(field.Index)
		}
	}
	return fields
}

func snakeFieldName(name string) string {
	runes := []rune(name)
	var key strings.Builder
	for i, char := range runes {
		if i > 0 && unicode.IsUpper(char) && !unicode.IsUpper(runes[i-1]) {
			key.WriteByte('_')
		}
		key.WriteRune(unicode.ToLower(char))
	}
	return key.String()
}

func (index fieldIndex) value(root reflect.Value) reflect.Value {
	field := root
	for _, position := range index {
		field = field.Field(position)
	}
	return field
}

func normalizeKey(key string) string {
	return strings.ReplaceAll(strings.TrimSpace(key), "-", "_")
}

func envKey(key string) string {
	return "MDL_" + strings.ToUpper(normalizeKey(key))
}

func envFieldKeys(fields map[string]fieldIndex) []string {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		if key == "paths" || key == "extractor" {
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sortedValueKeys[T any](entries map[string]T) []string {
	keys := make([]string, 0, len(entries))
	for key := range entries {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
