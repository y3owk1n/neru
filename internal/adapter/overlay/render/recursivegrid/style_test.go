package recursivegrid

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
	"github.com/y3owk1n/neru/v2/internal/config"
)

type mockThemeProvider struct {
	darkMode bool
}

func (m *mockThemeProvider) IsDarkMode() bool {
	return m.darkMode
}

func TestBuildStyle_ThemeColors(t *testing.T) {
	cfg := config.DefaultConfig().RecursiveGrid

	tests := []struct {
		name            string
		dark            bool
		highlight       string
		labelBackground string
		previewText     string
	}{
		{
			name:            "light theme",
			dark:            false,
			highlight:       config.RecursiveGridHighlightColorLight,
			labelBackground: config.RecursiveGridLabelBackgroundColorLight,
			previewText:     config.RecursiveGridSubKeyPreviewTextColorLight,
		},
		{
			name:            "dark theme",
			dark:            true,
			highlight:       config.RecursiveGridHighlightColorDark,
			labelBackground: config.RecursiveGridLabelBackgroundColorDark,
			previewText:     config.RecursiveGridSubKeyPreviewTextColorDark,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			style := BuildStyle(cfg, &mockThemeProvider{darkMode: testCase.dark})

			if got := style.HighlightColor(); got != testCase.highlight {
				t.Errorf("HighlightColor() = %q, want %q", got, testCase.highlight)
			}

			if got := style.LabelBackgroundColor(); got != testCase.labelBackground {
				t.Errorf("LabelBackgroundColor() = %q, want %q", got, testCase.labelBackground)
			}

			if got := style.SubKeyPreviewTextColor(); got != testCase.previewText {
				t.Errorf("SubKeyPreviewTextColor() = %q, want %q", got, testCase.previewText)
			}
		})
	}
}

// Sets the toggles explicitly because DefaultConfig differs by platform.
func TestBuildStyle_Toggles(t *testing.T) {
	for _, want := range []bool{true, false} {
		cfg := config.DefaultConfig().RecursiveGrid
		cfg.UI.LabelBackground = want
		cfg.UI.SubKeyPreview = want

		style := BuildStyle(cfg, &mockThemeProvider{})

		if got := style.LabelBackground(); got != want {
			t.Errorf("LabelBackground() = %v, want %v", got, want)
		}

		if got := style.SubKeyPreview(); got != want {
			t.Errorf("SubKeyPreview() = %v, want %v", got, want)
		}
	}
}

func TestBuildStyle_LabelBackground(t *testing.T) {
	cfg := config.DefaultConfig().RecursiveGrid
	cfg.UI.LabelBackground = true
	cfg.UI.LabelBackgroundColor = config.Color{Light: "#11223344", Dark: "#55667788"}
	cfg.UI.TextColor = config.Color{Light: "#FF111111", Dark: "#FFEEEEEE"}
	cfg.UI.HighlightColor = config.Color{Light: "#99ABCDEF", Dark: "#66FEDCBA"}
	cfg.UI.LabelBackgroundPaddingX = 9
	cfg.UI.LabelBackgroundPaddingY = 5
	cfg.UI.LabelBackgroundBorderRadius = 3
	cfg.UI.LabelBackgroundBorderWidth = 2

	tests := []struct {
		name            string
		dark            bool
		labelBackground string
		text            string
		highlight       string
	}{
		{
			name:            "light theme",
			dark:            false,
			labelBackground: "#11223344",
			text:            "#FF111111",
			highlight:       "#99ABCDEF",
		},
		{
			name:            "dark theme",
			dark:            true,
			labelBackground: "#55667788",
			text:            "#FFEEEEEE",
			highlight:       "#66FEDCBA",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			style := BuildStyle(cfg, &mockThemeProvider{darkMode: testCase.dark})

			if got := style.LabelBackgroundColor(); got != testCase.labelBackground {
				t.Errorf("LabelBackgroundColor() = %q, want %q", got, testCase.labelBackground)
			}

			if got := style.TextColor(); got != testCase.text {
				t.Errorf("TextColor() = %q, want %q", got, testCase.text)
			}

			if got := style.HighlightColor(); got != testCase.highlight {
				t.Errorf("HighlightColor() = %q, want %q", got, testCase.highlight)
			}

			if got := style.LabelBackgroundPaddingX(); got != 9 {
				t.Errorf("LabelBackgroundPaddingX() = %d, want 9", got)
			}

			if got := style.LabelBackgroundPaddingY(); got != 5 {
				t.Errorf("LabelBackgroundPaddingY() = %d, want 5", got)
			}

			if got := style.LabelBackgroundBorderRadius(); got != 3 {
				t.Errorf("LabelBackgroundBorderRadius() = %d, want 3", got)
			}

			if got := style.LabelBackgroundBorderWidth(); got != 2 {
				t.Errorf("LabelBackgroundBorderWidth() = %d, want 2", got)
			}
		})
	}
}

// The cases come from the old autohide rule.
func TestStyle_LabelFontSizeIn(t *testing.T) {
	tests := []struct {
		name       string
		cell       image.Rectangle
		fontSize   int
		multiplier float64
		want       bool
	}{
		{
			name:       "zero multiplier always shows",
			cell:       image.Rect(0, 0, 1, 1),
			fontSize:   100,
			multiplier: 0,
			want:       true,
		},
		{
			name:       "negative multiplier always shows",
			cell:       image.Rect(0, 0, 1, 1),
			fontSize:   100,
			multiplier: -2,
			want:       true,
		},
		{
			name:       "cell clears the threshold on both axes",
			cell:       image.Rect(0, 0, 30, 30),
			fontSize:   10,
			multiplier: 2, // threshold 20
			want:       true,
		},
		{
			name:       "cell exactly on the threshold shows",
			cell:       image.Rect(0, 0, 20, 20),
			fontSize:   10,
			multiplier: 2, // threshold 20
			want:       true,
		},
		{
			name:       "cell below the threshold hides",
			cell:       image.Rect(0, 0, 30, 30),
			fontSize:   20,
			multiplier: 2, // threshold 40
			want:       false,
		},
		{
			name:       "narrow cell hides even when tall enough",
			cell:       image.Rect(0, 0, 19, 100),
			fontSize:   10,
			multiplier: 2, // threshold 20
			want:       false,
		},
		{
			name:       "short cell hides even when wide enough",
			cell:       image.Rect(0, 0, 100, 19),
			fontSize:   10,
			multiplier: 2, // threshold 20
			want:       false,
		},
		{
			name:       "offset cell is measured by its size, not its position",
			cell:       image.Rect(500, 700, 530, 730),
			fontSize:   10,
			multiplier: 2, // threshold 20
			want:       true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			style := NewStyle(StyleOptions{
				FontSize:                testCase.fontSize,
				MinFontSize:             testCase.fontSize,
				LabelAutohideMultiplier: testCase.multiplier,
			})

			size, got := style.LabelFontSizeIn(1, testCase.cell)
			if got != testCase.want {
				t.Errorf(
					"LabelFontSizeIn(%v) show = %v, want %v",
					testCase.cell,
					got,
					testCase.want,
				)
			}

			if got && size != float64(testCase.fontSize) {
				t.Errorf(
					"LabelFontSizeIn(%v) = %v, want the configured %d",
					testCase.cell,
					size,
					testCase.fontSize,
				)
			}
		})
	}
}

func TestStyle_ARGBAccessors(t *testing.T) {
	style := BuildStyle(config.DefaultConfig().RecursiveGrid, &mockThemeProvider{})

	pairs := []struct {
		name string
		hex  string
		argb uint32
	}{
		{"line", style.LineColor(), style.LineColorARGB()},
		{"highlight", style.HighlightColor(), style.HighlightColorARGB()},
		{"text", style.TextColor(), style.TextColorARGB()},
		{"labelBackground", style.LabelBackgroundColor(), style.LabelBackgroundColorARGB()},
		{"previewText", style.SubKeyPreviewTextColor(), style.SubKeyPreviewTextColorARGB()},
	}

	for _, pair := range pairs {
		if want := badge.ParseHexARGB(pair.hex); pair.argb != want {
			t.Errorf("%s ARGB = %#08x, want %#08x (from %q)", pair.name, pair.argb, want, pair.hex)
		}
	}
}
