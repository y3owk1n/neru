package config

import (
	"math"
	"reflect"
	"strings"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// ValidateFinite refuses NaN and infinite floats anywhere in the schema. TOML
// and neru config set both accept nan and inf, and NaN passes every range
// check because comparisons with it are false. It walks the whole struct so new
// floats are covered, and runs first since no other check works on them.
func (c *Config) ValidateFinite() error {
	return finiteFloats(reflect.ValueOf(c).Elem(), "")
}

func finiteFloats(val reflect.Value, path string) error {
	switch val.Kind() { //nolint:exhaustive // only the kinds that can hold or contain a float matter
	case reflect.Float32, reflect.Float64:
		f := val.Float()
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"%s must be a finite number",
				path,
			)
		}
	case reflect.Pointer:
		if !val.IsNil() {
			return finiteFloats(val.Elem(), path)
		}
	case reflect.Struct:
		typ := val.Type()
		for index := range typ.NumField() {
			field := typ.Field(index)
			if !field.IsExported() {
				continue
			}

			name, _, _ := strings.Cut(field.Tag.Get("toml"), ",")
			if name == "" || name == "-" {
				// Untagged fields and the hotkey tables hold no floats, and
				// nothing below toml:"-" is a schema path.
				continue
			}

			err := finiteFloats(val.Field(index), joinPath(path, name))
			if err != nil {
				return err
			}
		}
	case reflect.Slice, reflect.Array:
		for index := range val.Len() {
			err := finiteFloats(val.Index(index), path)
			if err != nil {
				return err
			}
		}
	case reflect.Map:
		iter := val.MapRange()
		for iter.Next() {
			err := finiteFloats(iter.Value(), joinPath(path, iter.Key().String()))
			if err != nil {
				return err
			}
		}
	default:
	}

	return nil
}

func joinPath(prefix, name string) string {
	if prefix == "" {
		return name
	}

	return prefix + "." + name
}
