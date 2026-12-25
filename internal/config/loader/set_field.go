package loader

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/parity"
)

// SetField sets a Config field by dotted TOML path (e.g.
// "hints.hint_characters"). It fails on an unknown path or a value that won't
// convert.
func SetField(cfg *config.Config, path, value string) error {
	parts := strings.Split(path, ".")
	if len(parts) == 0 || parts[0] == "" {
		return derrors.New(derrors.CodeInvalidConfig, "config path cannot be empty")
	}

	removedErr := config.RefuseRemoved(path)
	if removedErr != nil {
		return removedErr
	}

	target := reflect.ValueOf(cfg).Elem()
	for partIdx, part := range parts {
		field := findFieldByTomlTag(target, part)
		if !field.IsValid() {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"unknown config field: %s (path element %q not found)",
				path, part,
			)
		}

		if partIdx == len(parts)-1 {
			if field.Type().Implements(perPlatformType) {
				return setEveryPlatform(field, value)
			}

			return setLeafValue(field, value)
		}

		target = derefStruct(field)
		if target.Kind() != reflect.Struct {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"%q in path %q is not a struct",
				part, path,
			)
		}
	}

	return nil
}

// perPlatformType is what every config.PerPlatform option implements.
var perPlatformType = reflect.TypeFor[interface{ PlatformValueType() reflect.Type }]()

// setEveryPlatform sets value on every platform of a PerPlatform option, like
// the single value form in a config file.
func setEveryPlatform(field reflect.Value, value string) error {
	for _, platform := range []parity.Platform{parity.Darwin, parity.Linux, parity.Windows} {
		err := setLeafValue(findFieldByTomlTag(field, string(platform)), value)
		if err != nil {
			return err
		}
	}

	return nil
}

// DeepCopyConfig returns a deep copy of cfg via a JSON round trip.
func DeepCopyConfig(cfg *config.Config) (*config.Config, error) {
	data, err := json.Marshal(cfg)
	if err != nil {
		return nil, derrors.Wrap(err, derrors.CodeSerializationFailed, "deep copy config")
	}

	var dst config.Config

	unmarshalErr := json.Unmarshal(data, &dst)
	if unmarshalErr != nil {
		return nil, derrors.Wrap(unmarshalErr, derrors.CodeSerializationFailed, "deep copy config")
	}

	return &dst, nil
}

func findFieldByTomlTag(target reflect.Value, tagName string) reflect.Value {
	typ := target.Type()
	for fieldIdx := range typ.NumField() {
		field := typ.Field(fieldIdx)

		tag := field.Tag.Get("toml")
		if tag == "" {
			tag = field.Name
		}

		if idx := strings.Index(tag, ","); idx >= 0 {
			tag = tag[:idx]
		}

		if tag == tagName {
			return target.Field(fieldIdx)
		}
	}

	return reflect.Value{}
}

func derefStruct(field reflect.Value) reflect.Value {
	for field.Kind() == reflect.Pointer {
		if field.IsNil() {
			field.Set(reflect.New(field.Type().Elem()))
		}

		field = field.Elem()
	}

	return field
}

// setLeafValue handles the kinds config uses (String, Int, Float, Bool, Slice,
// Struct). Others can't appear in a valid path.
//
//nolint:exhaustive
func setLeafValue(field reflect.Value, value string) error {
	field = derefStruct(field)

	switch field.Kind() {
	case reflect.String:
		field.SetString(value)

	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return derrors.Newf(derrors.CodeInvalidConfig, "cannot parse %q as integer", value)
		}

		field.SetInt(n)

	case reflect.Float32, reflect.Float64:
		f, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return derrors.Newf(derrors.CodeInvalidConfig, "cannot parse %q as float", value)
		}

		field.SetFloat(f)

	case reflect.Bool:
		b, err := strconv.ParseBool(value)
		if err != nil {
			return derrors.Newf(derrors.CodeInvalidConfig, "cannot parse %q as boolean", value)
		}

		field.SetBool(b)

	case reflect.Slice:
		switch {
		case field.Type() == reflect.TypeFor[config.StringOrStringArray]():
			steps, err := parseSteps(value)
			if err != nil {
				return err
			}

			field.Set(reflect.ValueOf(steps))
		case field.Type().Elem().Kind() == reflect.String:
			items := parseStringSlice(value)

			sl := reflect.MakeSlice(field.Type(), len(items), len(items))
			for i, s := range items {
				sl.Index(i).SetString(s)
			}

			field.Set(sl)
		default:
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"unsupported slice element type for %s",
				field.Type(),
			)
		}

	case reflect.Struct:
		if field.Type().Name() != "Color" {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"cannot set struct field %q directly. Use a dotted path to a leaf field or provide a JSON object",
				field.Type().Name(),
			)
		}

		field.Set(reflect.ValueOf(parseColorValue(value)))

	default:
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"unsupported config field type: %s",
			field.Type(),
		)
	}

	return nil
}

// parseSteps reads binding steps like the config file does, one step or a
// TOML array. It never splits on commas since steps can contain them. Only an
// array starts with "[".
func parseSteps(value string) (config.StringOrStringArray, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}

	if !strings.HasPrefix(value, "[") {
		return config.StringOrStringArray{value}, nil
	}

	var holder struct {
		Steps config.StringOrStringArray `toml:"steps"`
	}

	_, err := toml.Decode("steps = "+value, &holder)
	if err != nil {
		return nil, derrors.Wrap(
			err,
			derrors.CodeInvalidConfig,
			"cannot parse steps as a TOML array",
		)
	}

	return holder.Steps, nil
}

func parseStringSlice(value string) []string {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
		inner := strings.TrimSpace(value[1 : len(value)-1])
		if inner == "" {
			return nil
		}

		var out []string
		for item := range strings.SplitSeq(inner, ",") {
			item = strings.TrimSpace(item)

			item = strings.Trim(item, `"'`)
			if item != "" {
				out = append(out, item)
			}
		}

		return out
	}

	if value == "" {
		return nil
	}

	var out []string
	for item := range strings.SplitSeq(value, ",") {
		item = strings.TrimSpace(item)
		if item != "" {
			out = append(out, item)
		}
	}

	return out
}

func parseColorValue(value string) config.Color {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "{") && strings.HasSuffix(value, "}") {
		var m map[string]string

		err := json.Unmarshal([]byte(value), &m)
		if err == nil {
			return config.Color{Light: m["light"], Dark: m["dark"]}
		}
	}

	return config.Color{Light: value, Dark: value}
}

// ValidateConfigSetField checks that path is settable and value parses, by
// setting it on a scratch default config. The CLI runs it before sending the
// change. The daemon does full validation.
func ValidateConfigSetField(path, value string) error {
	return SetField(config.DefaultConfig(), path, value)
}

// unknownField is returned by ConfigFieldType when the path cannot be resolved.
const unknownField = "unknown"

// ConfigFieldType returns a human-readable type hint for a config path.
//
//nolint:exhaustive // config paths enumerate only leaf-bearing kinds
func ConfigFieldType(path string) string {
	cfg := config.DefaultConfig()
	target := reflect.ValueOf(cfg).Elem()

	parts := strings.Split(path, ".")
	for partIdx, part := range parts {
		field := findFieldByTomlTag(target, part)
		if !field.IsValid() {
			return unknownField
		}

		// Middle elements must be structs, or findFieldByTomlTag panics on
		// NumField.
		if partIdx < len(parts)-1 {
			target = derefStruct(field)
			if target.Kind() != reflect.Struct {
				return unknownField
			}

			continue
		}

		target = field
	}

	if !target.IsValid() {
		return unknownField
	}

	target = derefStruct(target)
	switch target.Kind() {
	case reflect.String:
		return "string"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return "integer"
	case reflect.Float32, reflect.Float64:
		return "float"
	case reflect.Bool:
		return "boolean"
	case reflect.Slice:
		return "array"
	case reflect.Struct:
		if target.Type().Name() == "Color" {
			return "color (#RGB/#RRGGBB/#AARRGGBB or JSON object)"
		}

		return "object"
	default:
		return fmt.Sprintf("unknown (%s)", target.Kind())
	}
}
