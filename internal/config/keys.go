package config

import (
	"reflect"
	"runtime"
	"strings"

	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/action"
	"github.com/y3owk1n/neru/internal/domain/keyvocab"
)

// StringOrStringArray unmarshals from a TOML string or array of strings.
type StringOrStringArray []string

// UnmarshalTOML accepts a string or an array of strings.
func (s *StringOrStringArray) UnmarshalTOML(value any) error {
	switch val := value.(type) {
	case string:
		*s = []string{val}

	case []any:
		*s = make([]string, 0, len(val))
		for _, a := range val {
			actionStr, ok := a.(string)
			if !ok {
				return derrors.Newf(derrors.CodeInvalidConfig, "expected string, got %T", a)
			}

			*s = append(*s, actionStr)
		}

	case []string:
		*s = val

	default:
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"cannot unmarshal %T into StringOrStringArray",
			value,
		)
	}

	return nil
}

// IsValidNamedKey reports whether key is a named key, case-insensitive. The
// set lives in internal/domain/keyvocab.
func IsValidNamedKey(key string) bool {
	return keyvocab.IsNamedKey(key)
}

// CanonicalNamedKeyForm returns a named key's display form ("pagedown" gives
// "PageDown", "f1" gives "F1"). Unknown keys come back unchanged with false.
func CanonicalNamedKeyForm(key string) (string, bool) {
	return keyvocab.NamedKeyDisplay(key)
}

// NormalizeKey is keyvocab.NormalizeKeyForComparison with Primary resolved by
// this table, for comparing keys while a config loads or validates.
func (p PrimaryModifierConfig) NormalizeKey(key string) string {
	return keyvocab.NormalizeKeyWithPrimary(key, p.token(runtime.GOOS))
}

// UsePrimaryModifier sets what Primary means process-wide, for hotkeys and
// action modifiers. The daemon calls it on each config it adopts. The value
// lives in internal/domain/action.
func UsePrimaryModifier(table PrimaryModifierConfig) {
	switch table.token(runtime.GOOS) {
	case keyvocab.ModifierCmd:
		action.UsePrimaryModifier(action.ModCmd)
	case keyvocab.ModifierAlt:
		action.UsePrimaryModifier(action.ModAlt)
	default:
		action.UsePrimaryModifier(action.ModCtrl)
	}
}

// ForOS returns the modifier written for goos.
func (p PrimaryModifierConfig) ForOS(goos string) string {
	return PerPlatform[string](p).ForOS(goos)
}

// PlatformValueType returns the type of one platform's modifier name.
func (p PrimaryModifierConfig) PlatformValueType() reflect.Type {
	return PerPlatform[string](p).PlatformValueType()
}

// UnmarshalTOML reads the table as PerPlatform does.
func (p *PrimaryModifierConfig) UnmarshalTOML(data any) error {
	return (*PerPlatform[string])(p).UnmarshalTOML(data)
}

// token returns the comparison token for goos's modifier. An empty entry
// reads as the default, for a Config built in code.
func (p PrimaryModifierConfig) token(goos string) string {
	name := p.ForOS(goos)
	if strings.TrimSpace(name) == "" {
		name = defaultPrimaryModifier().ForOS(goos)
	}

	return keyvocab.ComparisonModifier(name, "")
}
