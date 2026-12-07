package loader_test

import (
	"strings"
	"testing"
)

func TestLoadWithValidation_PrimaryModMerge(t *testing.T) {
	result, _ := loadWithObservedLogger(t, `
[general]
primary_modifier = { linux = "Super" }
`, "")

	if result.ValidationError != nil {
		t.Fatalf("load refused: %v", result.ValidationError)
	}

	got := result.Config.General.PrimaryModifier
	if got.Linux != "Super" || got.Darwin != "Cmd" || got.Windows != "Ctrl" {
		t.Errorf(
			"primary_modifier = %+v, want linux Super with darwin Cmd and windows Ctrl kept",
			got,
		)
	}
}

func TestLoadWithValidation_PrimaryModTable(t *testing.T) {
	tests := []struct {
		name    string
		general string
		wantErr bool
	}{
		{name: "default table keeps them apart", general: "", wantErr: false},
		{
			name:    "alt table makes them one chord",
			general: `primary_modifier = { darwin = "Alt", linux = "Alt", windows = "Alt" }`,
			wantErr: true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			result, _ := loadWithObservedLogger(t, `
[general]
`+testCase.general+`

[hotkeys]
"Primary+Shift+X" = "hints"
"Alt+Shift+X" = "grid"
`, "")

			err := result.ValidationError
			if (err != nil) != testCase.wantErr {
				t.Fatalf("ValidationError = %v, wantErr %v", err, testCase.wantErr)
			}

			if err != nil && !strings.Contains(err.Error(), "duplicate") {
				t.Errorf("ValidationError = %v, want it to name the duplicate", err)
			}
		})
	}
}

func TestLoadWithValidation_PrimaryModOverride(t *testing.T) {
	result, _ := loadWithObservedLogger(t, `
[general]
primary_modifier = { darwin = "Ctrl", linux = "Ctrl", windows = "Ctrl" }

[hotkeys]
"Primary+Shift+X" = "hints"
"Ctrl+Shift+X" = "grid"
`, `
[general.primary_modifier]
darwin = "Alt"
linux = "Alt"
windows = "Alt"
`)

	if result.ValidationError != nil {
		t.Fatalf("load refused: %v", result.ValidationError)
	}

	if got := result.Config.General.PrimaryModifier.Linux; got != "Alt" {
		t.Errorf("primary_modifier.linux = %q, want the override's Alt", got)
	}
}
