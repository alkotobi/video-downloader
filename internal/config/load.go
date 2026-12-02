// Loading, merging and validation of config documents into core.Options.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"sort"

	"mdl/internal/core"
)

// Load resolves options from defaults, config files and environment variables.
// Paths are ordered highest priority first: later files are applied first, so
// earlier files override them. lookup resolves environment variable names and
// may be nil to disable environment overrides and expansion. Unknown config
// keys are returned sorted and deduplicated; they are not errors. A missing
// config file is skipped. Errors report the file, line and key when available.
func Load(paths []string, lookup func(string) (string, bool)) (*core.Options, []string, error) {
	if lookup == nil {
		lookup = func(string) (string, bool) { return "", false }
	}
	opts := core.DefaultOptions()
	root := reflect.ValueOf(&opts).Elem()
	fields := optionFieldIndexes(root.Type())
	unknown := make(map[string]struct{})
	documents := make([]*document, 0, len(paths))

	for _, path := range paths {
		doc, err := readDocument(path, lookup)
		if err != nil {
			return nil, nil, err
		}
		if doc == nil {
			continue
		}
		documents = append(documents, doc)
		collectUnknown(doc, fields, unknown)
	}

	extractors := make(map[string]map[string]any)
	for i := len(documents) - 1; i >= 0; i-- {
		doc := documents[i]
		if err := applyDocument(root, fields, doc); err != nil {
			return nil, nil, fmt.Errorf("apply %s: %w", doc.source, err)
		}
		mergeExtractors(extractors, doc)
	}
	if err := convertValue(root.FieldByName("Extractor"), mapValue(extractors)); err != nil {
		return nil, nil, fmt.Errorf("apply extractor overrides: %w", err)
	}
	if err := applyEnvironment(root, fields, lookup); err != nil {
		return nil, nil, fmt.Errorf("apply environment: %w", err)
	}
	return &opts, sortedKeys(unknown), nil
}

func readDocument(path string, lookup func(string) (string, bool)) (*document, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}
	doc, err := parseDocument(data, lookup)
	if err != nil {
		return nil, fmt.Errorf("parse config %q: %w", path, err)
	}
	doc.source = path
	return doc, nil
}

func collectUnknown(doc *document, fields map[string]fieldIndex, unknown map[string]struct{}) {
	for _, key := range sortedValueKeys(doc.values) {
		if _, ok := fields[normalizeKey(key)]; !ok {
			unknown[normalizeKey(key)] = struct{}{}
		}
	}
	for _, key := range sortedValueKeys(doc.paths) {
		if normalizeKey(key) != "home" && normalizeKey(key) != "temp" {
			unknown[normalizeKey(key)] = struct{}{}
		}
	}
}

func applyDocument(root reflect.Value, fields map[string]fieldIndex, doc *document) error {
	for _, key := range sortedValueKeys(doc.values) {
		normalized := normalizeKey(key)
		index, ok := fields[normalized]
		if !ok {
			continue
		}
		if err := convertValue(index.value(root), doc.values[key]); err != nil {
			return fmt.Errorf("%s: %w", normalized, err)
		}
	}
	for _, key := range sortedValueKeys(doc.paths) {
		if err := applyPath(root, normalizeKey(key), doc.paths[key]); err != nil {
			return err
		}
	}
	return nil
}

func applyPath(root reflect.Value, key string, input value) error {
	var name string
	switch key {
	case "home":
		name = "Home"
	case "temp":
		name = "Temp"
	default:
		return nil
	}
	target := root.FieldByName("Paths").FieldByName(name)
	if err := convertValue(target, input); err != nil {
		return fmt.Errorf("paths.%s: %w", key, err)
	}
	return nil
}

func mergeExtractors(destination map[string]map[string]any, doc *document) {
	for _, name := range sortedValueKeys(doc.extractors) {
		if destination[name] == nil {
			destination[name] = make(map[string]any)
		}
		for _, key := range sortedValueKeys(doc.extractors[name]) {
			destination[name][normalizeKey(key)] = doc.extractors[name][key].asAny()
		}
	}
}

func applyEnvironment(root reflect.Value, fields map[string]fieldIndex, lookup func(string) (string, bool)) error {
	for _, key := range envFieldKeys(fields) {
		raw, ok := lookup(envKey(key))
		if !ok {
			continue
		}
		input, err := parseEnvValue(raw, lookup)
		if err != nil {
			return fmt.Errorf("%s: %w", envKey(key), err)
		}
		if err := convertValue(fields[key].value(root), input); err != nil {
			return fmt.Errorf("%s: %w", envKey(key), err)
		}
	}
	return nil
}

func sortedKeys(keys map[string]struct{}) []string {
	result := make([]string, 0, len(keys))
	for key := range keys {
		result = append(result, key)
	}
	sort.Strings(result)
	return result
}
