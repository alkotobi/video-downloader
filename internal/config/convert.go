// Conversion of parsed config values into core.Options fields via reflection.
package config

import (
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"
)

func convertValue(target reflect.Value, input value) error {
	if !target.CanSet() {
		return fmt.Errorf("target field is not settable")
	}
	if target.Type() == reflect.TypeOf(time.Duration(0)) {
		duration, err := valueDuration(input)
		if err != nil {
			return err
		}
		target.SetInt(int64(duration))
		return nil
	}
	switch target.Kind() {
	case reflect.String:
		text, err := valueString(input)
		if err != nil {
			return err
		}
		target.SetString(text)
	case reflect.Bool:
		flag, err := valueBool(input)
		if err != nil {
			return err
		}
		target.SetBool(flag)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		integer, err := valueInt(input)
		if err != nil {
			return err
		}
		if target.OverflowInt(integer) {
			return fmt.Errorf("integer %d overflows %s", integer, target.Type())
		}
		target.SetInt(integer)
	case reflect.Float32, reflect.Float64:
		number, err := valueFloat(input)
		if err != nil {
			return err
		}
		if target.OverflowFloat(number) {
			return fmt.Errorf("float %g overflows %s", number, target.Type())
		}
		target.SetFloat(number)
	case reflect.Slice:
		if target.Type().Elem().Kind() != reflect.String {
			return fmt.Errorf("unsupported slice type %s", target.Type())
		}
		items, err := valueStrings(input)
		if err != nil {
			return err
		}
		result := reflect.MakeSlice(target.Type(), len(items), len(items))
		for i, item := range items {
			result.Index(i).SetString(item)
		}
		target.Set(result)
	case reflect.Map:
		return convertMap(target, input)
	default:
		return fmt.Errorf("unsupported target type %s", target.Type())
	}
	return nil
}

func convertMap(target reflect.Value, input value) error {
	if input.kind != kindMap {
		return fmt.Errorf("expected table, got %s", valueKindName(input.kind))
	}
	if target.Type().Elem().Kind() != reflect.Map {
		return fmt.Errorf("unsupported map type %s", target.Type())
	}
	result := reflect.MakeMap(target.Type())
	for name, entries := range input.maps {
		inner := reflect.MakeMap(target.Type().Elem())
		for key, item := range entries {
			converted, err := anyToValue(item, inner.Type().Elem())
			if err != nil {
				return fmt.Errorf("key %s.%s: %w", name, key, err)
			}
			inner.SetMapIndex(reflect.ValueOf(key), converted)
		}
		result.SetMapIndex(reflect.ValueOf(name), inner)
	}
	target.Set(result)
	return nil
}

func anyToValue(item any, target reflect.Type) (reflect.Value, error) {
	if item == nil {
		return reflect.Zero(target), nil
	}
	converted := reflect.ValueOf(item)
	if converted.Type().AssignableTo(target) {
		return converted, nil
	}
	if converted.Type().ConvertibleTo(target) {
		return converted.Convert(target), nil
	}
	return reflect.Value{}, fmt.Errorf("cannot convert %T to %s", item, target)
}

func valueString(input value) (string, error) {
	switch input.kind {
	case kindString:
		return input.str, nil
	case kindBool:
		return strconv.FormatBool(input.boolean), nil
	case kindInt:
		return strconv.FormatInt(input.integer, 10), nil
	case kindFloat:
		return strconv.FormatFloat(input.float, 'g', -1, 64), nil
	case kindStrings:
		return strings.Join(input.strs, ","), nil
	default:
		return "", fmt.Errorf("expected scalar, got %s", valueKindName(input.kind))
	}
}

func valueBool(input value) (bool, error) {
	switch input.kind {
	case kindBool:
		return input.boolean, nil
	case kindString:
		flag, err := strconv.ParseBool(input.str)
		if err != nil {
			return false, fmt.Errorf("invalid bool %q: %w", input.str, err)
		}
		return flag, nil
	case kindInt:
		return input.integer != 0, nil
	default:
		return false, fmt.Errorf("expected bool or string, got %s", valueKindName(input.kind))
	}
}

func valueInt(input value) (int64, error) {
	switch input.kind {
	case kindInt:
		return input.integer, nil
	case kindFloat:
		if input.float != math.Trunc(input.float) {
			return 0, fmt.Errorf("invalid int %g: not a whole number", input.float)
		}
		return int64(input.float), nil
	case kindString:
		integer, err := strconv.ParseInt(input.str, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid int %q: %w", input.str, err)
		}
		return integer, nil
	default:
		return 0, fmt.Errorf("expected int or string, got %s", valueKindName(input.kind))
	}
}

func valueFloat(input value) (float64, error) {
	switch input.kind {
	case kindFloat:
		return input.float, nil
	case kindInt:
		return float64(input.integer), nil
	case kindString:
		number, err := strconv.ParseFloat(input.str, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid float %q: %w", input.str, err)
		}
		return number, nil
	default:
		return 0, fmt.Errorf("expected float or string, got %s", valueKindName(input.kind))
	}
}

func valueDuration(input value) (time.Duration, error) {
	switch input.kind {
	case kindString:
		duration, err := time.ParseDuration(input.str)
		if err != nil {
			return 0, fmt.Errorf("invalid duration %q: %w", input.str, err)
		}
		return duration, nil
	case kindInt:
		return time.Duration(input.integer) * time.Second, nil
	case kindFloat:
		return time.Duration(input.float * float64(time.Second)), nil
	default:
		return 0, fmt.Errorf("expected duration string or number, got %s", valueKindName(input.kind))
	}
}

func valueStrings(input value) ([]string, error) {
	switch input.kind {
	case kindStrings:
		return append([]string(nil), input.strs...), nil
	case kindString:
		return []string{input.str}, nil
	default:
		text, err := valueString(input)
		if err != nil {
			return nil, err
		}
		return []string{text}, nil
	}
}

func valueKindName(kind valueKind) string {
	switch kind {
	case kindString:
		return "string"
	case kindBool:
		return "bool"
	case kindInt:
		return "int"
	case kindFloat:
		return "float"
	case kindStrings:
		return "array of strings"
	case kindMap:
		return "table"
	default:
		return "unknown"
	}
}
