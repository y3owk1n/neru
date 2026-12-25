package config

import (
	"fmt"
	"regexp"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// ColorPattern matches #RGB, #RRGGBB or #AARRGGBB. SolidColorPattern drops
// the alpha form, for the theme palette. The config schema repeats both.
const (
	ColorPattern      = `^#([A-Fa-f0-9]{3}|[A-Fa-f0-9]{6}|[A-Fa-f0-9]{8})$`
	SolidColorPattern = `^#([A-Fa-f0-9]{3}|[A-Fa-f0-9]{6})$`
)

var (
	colorRegex      = regexp.MustCompile(ColorPattern)
	solidColorRegex = regexp.MustCompile(SolidColorPattern)
)

// Color is one value for both themes, or separate light and dark values.
type Color struct {
	Light string `json:"light" toml:"light"`
	Dark  string `json:"dark"  toml:"dark"`
}

// errUnsupportedColorType is returned when a color is neither a string nor a
// table.
var errUnsupportedColorType = derrors.New(derrors.CodeInvalidConfig, "unsupported color type")

// UnmarshalTOML accepts a plain string for both themes, or an inline table
// with "light" and "dark" keys.
func (c *Color) UnmarshalTOML(data any) error {
	switch val := data.(type) {
	case string:
		c.Light = val
		c.Dark = val
	case map[string]any:
		if light, ok := val["light"]; ok {
			lightStr, isStr := light.(string)
			if !isStr {
				return derrors.Newf(
					derrors.CodeInvalidConfig,
					"color 'light' must be a string, got %T",
					light,
				)
			}

			c.Light = lightStr
		}

		if dark, ok := val["dark"]; ok {
			darkStr, isStr := dark.(string)
			if !isStr {
				return derrors.Newf(
					derrors.CodeInvalidConfig,
					"color 'dark' must be a string, got %T",
					dark,
				)
			}

			c.Dark = darkStr
		}
	default:
		return errUnsupportedColorType
	}

	return nil
}

// MarshalTOML writes a plain string when light and dark match, else an inline
// table.
func (c *Color) MarshalTOML() ([]byte, error) {
	if c.Light == c.Dark {
		return fmt.Appendf(nil, `"%s"`, c.Light), nil
	}

	return fmt.Appendf(nil, `{ light = "%s", dark = "%s" }`, c.Light, c.Dark), nil
}

// IsEmpty returns true if both light and dark colors are empty.
func (c *Color) IsEmpty() bool {
	return c.Light == "" && c.Dark == ""
}

// IsSameForBothThemes returns true if light and dark are the same value.
func (c *Color) IsSameForBothThemes() bool {
	return c.Light == c.Dark
}

// ForTheme returns the color for the current theme, falling back to the
// given defaults for an unset variant.
func (c *Color) ForTheme(theme ThemeProvider, defaultLight, defaultDark string) string {
	light := c.Light
	dark := c.Dark

	if light == "" {
		light = defaultLight
	}

	if dark == "" {
		dark = defaultDark
	}

	if theme != nil && theme.IsDarkMode() {
		return dark
	}

	return light
}

// ForThemeWithOverride resolves the receiver (per-mode override), then
// uiDefault, then the hardcoded defaults.
func (c *Color) ForThemeWithOverride(
	uiDefault Color,
	theme ThemeProvider,
	defaultLight, defaultDark string,
) string {
	effLight := c.Light
	effDark := c.Dark

	if effLight == "" {
		effLight = uiDefault.Light
	}

	if effDark == "" {
		effDark = uiDefault.Dark
	}

	return (&Color{Light: effLight, Dark: effDark}).ForTheme(theme, defaultLight, defaultDark)
}

// Validate checks if the color values are valid hex colors.
func (c *Color) Validate(fieldName string) error {
	if c.Light != "" && !colorRegex.MatchString(c.Light) {
		msg := fmt.Sprintf("%s (light) has invalid color format: %s", fieldName, c.Light)

		return derrors.New(derrors.CodeInvalidConfig, msg)
	}

	if c.Dark != "" && !colorRegex.MatchString(c.Dark) {
		msg := fmt.Sprintf("%s (dark) has invalid color format: %s", fieldName, c.Dark)

		return derrors.New(derrors.CodeInvalidConfig, msg)
	}

	return nil
}

// ValidateSolidColor checks color is #RGB or #RRGGBB. Unlike Color.Validate
// it rejects #AARRGGBB.
func ValidateSolidColor(color, fieldName string) error {
	if color == "" {
		return nil
	}

	if !solidColorRegex.MatchString(color) {
		msg := fmt.Sprintf("%s must be a solid hex color (#RGB or #RRGGBB): %s", fieldName, color)

		return derrors.New(derrors.CodeInvalidConfig, msg)
	}

	return nil
}
