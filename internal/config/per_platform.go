package config

import (
	"reflect"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/parity"
)

// PerPlatform is an option with a value per platform, so one config file can
// serve several machines. Anything not darwin or windows reads linux.
//
// Write it as one value for all three, or a table keyed by platform:
//
//	shell = ["/bin/zsh", "-lc"]
//
//	[general.shell]
//	darwin = ["/bin/zsh", "-lc"]
//	windows = ['C:\Windows\System32\cmd.exe', "/c"]
//
// A table leaves unnamed platforms at their current value.
type PerPlatform[T any] struct {
	Darwin  T `json:"darwin"  toml:"darwin"`
	Linux   T `json:"linux"   toml:"linux"`
	Windows T `json:"windows" toml:"windows"`
}

// ForOS returns the value for goos.
func (p PerPlatform[T]) ForOS(goos string) T {
	if parity.Platform(goos) == parity.Darwin {
		return p.Darwin
	}

	if parity.Platform(goos) == parity.Windows {
		return p.Windows
	}

	return p.Linux
}

// platformEntry is one platform's value, named by the key the file uses.
type platformEntry[T any] struct {
	platform parity.Platform
	value    T
}

// entries lists each platform and value in a fixed order, so a check can name
// the entry it refuses.
func (p PerPlatform[T]) entries() []platformEntry[T] {
	return []platformEntry[T]{
		{parity.Darwin, p.Darwin},
		{parity.Linux, p.Linux},
		{parity.Windows, p.Windows},
	}
}

// PlatformValueType returns T. The config schema uses it for the single-value
// form.
func (p PerPlatform[T]) PlatformValueType() reflect.Type {
	return reflect.TypeFor[T]()
}

// UnmarshalTOML reads one value for every platform, or a table that sets the
// platforms it names. Unknown keys are refused here since the decoder can't
// flag them.
func (p *PerPlatform[T]) UnmarshalTOML(data any) error {
	table, isTable := data.(map[string]any)
	if !isTable {
		value, err := decodePlatformValue[T](data)
		if err != nil {
			return err
		}

		p.Darwin, p.Linux, p.Windows = value, value, value

		return nil
	}

	for key, raw := range table {
		value, err := decodePlatformValue[T](raw)
		if err != nil {
			return derrors.Newf(derrors.CodeInvalidConfig, "%s: %v", key, err)
		}

		switch parity.Platform(key) {
		case parity.Darwin:
			p.Darwin = value
		case parity.Linux:
			p.Linux = value
		case parity.Windows:
			p.Windows = value
		default:
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"%q is not a platform. Use darwin, linux or windows",
				key,
			)
		}
	}

	return nil
}

// decodePlatformValue converts a decoded TOML value into T.
func decodePlatformValue[T any](data any) (T, error) {
	var value T

	switch target := any(&value).(type) {
	case *string:
		text, isString := data.(string)
		if !isString {
			return value, derrors.Newf(derrors.CodeInvalidConfig, "must be a string, got %T", data)
		}

		*target = text
	case *[]string:
		items, isArray := data.([]any)
		if !isArray {
			return value, derrors.Newf(
				derrors.CodeInvalidConfig,
				"must be an array of strings, got %T",
				data,
			)
		}

		*target = make([]string, 0, len(items))

		for _, item := range items {
			text, isString := item.(string)
			if !isString {
				return value, derrors.Newf(
					derrors.CodeInvalidConfig,
					"must be an array of strings, got an element of %T",
					item,
				)
			}

			*target = append(*target, text)
		}
	default:
		return value, derrors.Newf(
			derrors.CodeInternal,
			"PerPlatform cannot decode a %T",
			value,
		)
	}

	return value, nil
}
