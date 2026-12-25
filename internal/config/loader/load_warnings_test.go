package loader_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/config/loader"
)

// accelInertWarning is the warning for accel_enabled with repeat off.
const accelInertWarning = "held_repeat.accel_enabled has no effect while held_repeat.enabled is false"

// ADR 0002 and ADR 0006.
func TestLoadWithValidation_InertAccel(t *testing.T) {
	result, logs := loadWithObservedLogger(t, `
[held_repeat]
enabled = false
accel_enabled = true
`, "")

	if result.ValidationError != nil {
		t.Fatalf("an inert setting was refused: %v", result.ValidationError)
	}

	if want := []string{accelInertWarning}; !slices.Equal(result.Warnings, want) {
		t.Errorf("result.Warnings = %q, want %q", result.Warnings, want)
	}

	// A warning doesn't undo the setting.
	if !result.Config.HeldRepeat.AccelEnabled {
		t.Error("held_repeat.accel_enabled was cleared, want it left as written")
	}

	// Logged once. The daemon logs the result, so the check must not log too.
	if got := countLogged(logs, accelInertWarning); got != 1 {
		t.Errorf("the warning was logged %d times, want exactly 1", got)
	}
}

func TestLoadWithValidation_AccelOverrideOff(t *testing.T) {
	result, logs := loadWithObservedLogger(t, `
[held_repeat]
enabled = true
accel_enabled = true
`, `
[held_repeat]
enabled = false
`)

	if result.ValidationError != nil {
		t.Fatalf("an inert setting was refused: %v", result.ValidationError)
	}

	if !slices.Contains(result.Warnings, accelInertWarning) {
		t.Errorf("result.Warnings = %q, want it to contain %q", result.Warnings, accelInertWarning)
	}

	if got := countLogged(logs, accelInertWarning); got != 1 {
		t.Errorf("the warning was logged %d times, want exactly 1", got)
	}
}

func TestLoadWithValidation_AccelOverrideOn(t *testing.T) {
	result, logs := loadWithObservedLogger(t, `
[held_repeat]
enabled = false
accel_enabled = true
`, `
[held_repeat]
enabled = true
`)

	if result.ValidationError != nil {
		t.Fatalf("the config was refused: %v", result.ValidationError)
	}

	if slices.Contains(result.Warnings, accelInertWarning) {
		t.Errorf("result.Warnings = %q, want the override to have answered it", result.Warnings)
	}

	if got := countLogged(logs, accelInertWarning); got != 0 {
		t.Errorf("the answered warning was logged %d times, want none", got)
	}
}

func TestLoadWithValidation_WarningsOverride(t *testing.T) {
	result, _ := loadWithObservedLogger(t, `
[hotkeys]
"Primary+Shift+J" = "hints --repeat"
`, `
[hints.ui]
font_size = 30
`)

	if result.ValidationError != nil {
		t.Fatalf("the config was refused: %v", result.ValidationError)
	}

	want := "hotkeys.Primary+Shift+J: --repeat requires --action"
	if !slices.Contains(result.Warnings, want) {
		t.Errorf("result.Warnings = %q, want it to contain %q", result.Warnings, want)
	}
}

// #1281. Only LoadResult.Written tells a typed label from an inferred one.
func TestLoadWithValidation_RedundantLabel(t *testing.T) {
	result, _ := loadWithObservedLogger(t, `
[grid]
characters = "ab c"
row_labels = "AB C"
`, "")

	if result.ValidationError != nil {
		t.Fatalf("an untypeable label was refused: %v", result.ValidationError)
	}

	for _, field := range []string{"grid.characters", "grid.row_labels"} {
		reported := 0

		for _, warning := range result.Warnings {
			if strings.Contains(warning, field) && strings.Contains(warning, "cannot be typed") {
				reported++
			}
		}

		if reported != 1 {
			t.Errorf("result.Warnings = %q, want the space reported once against %s",
				result.Warnings, field)
		}
	}

	// Column labels were left empty, so they aren't named.
	for _, warning := range result.Warnings {
		if strings.Contains(warning, "grid.col_labels") {
			t.Errorf("result.Warnings = %q, want none naming grid.col_labels", result.Warnings)
		}
	}
}

func TestLoadWithValidation_InferredLabel(t *testing.T) {
	result, _ := loadWithObservedLogger(t, `
[grid]
characters = "ab c"
`, "")

	if result.ValidationError != nil {
		t.Fatalf("an untypeable character was refused: %v", result.ValidationError)
	}

	if len(result.Warnings) != 1 {
		t.Fatalf("result.Warnings = %q, want exactly one naming grid.characters",
			result.Warnings)
	}

	if !strings.Contains(result.Warnings[0], "grid.characters") {
		t.Errorf("result.Warnings = %q, want it to name grid.characters", result.Warnings)
	}
}

// loadWithObservedLogger writes the config and optional override files, then
// loads them with a recording logger. configure hooks run before the load.
func loadWithObservedLogger(
	t *testing.T,
	configTOML, overrideTOML string,
	configure ...func(*loader.Service) *loader.Service,
) (*config.LoadResult, *observer.ObservedLogs) {
	t.Helper()

	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")

	writeErr := os.WriteFile(path, []byte(configTOML), 0o600)
	if writeErr != nil {
		t.Fatalf("WriteFile: %v", writeErr)
	}

	if overrideTOML != "" {
		overrideErr := os.WriteFile(
			filepath.Join(dir, "config.override.toml"),
			[]byte(overrideTOML),
			0o600,
		)
		if overrideErr != nil {
			t.Fatalf("WriteFile override: %v", overrideErr)
		}
	}

	core, logs := observer.New(zap.WarnLevel)

	svc := loader.NewService(nil, path, zap.New(core), nil)
	for _, hook := range configure {
		svc = hook(svc)
	}

	result := svc.LoadWithValidation(path)
	if result == nil || result.Config == nil {
		t.Fatalf("LoadWithValidation returned no config")
	}

	return result, logs
}

// countLogged counts log entries that mention text in the message or any field.
func countLogged(logs *observer.ObservedLogs, text string) int {
	count := 0

	for _, entry := range logs.All() {
		if strings.Contains(entry.Message, text) {
			count++

			continue
		}

		for _, field := range entry.Context {
			if strings.Contains(field.String, text) {
				count++

				break
			}
		}
	}

	return count
}

func TestLoadWithValidation_DisabledNoDefault(t *testing.T) {
	result, _ := loadWithObservedLogger(t, `
[hotkeys]
"Primary+Shift+F12" = "__disabled__"

[hints.hotkeys]
"F12" = "__disabled__"
`, "")

	if result.ValidationError != nil {
		t.Fatalf("a __disabled__ entry was refused: %v", result.ValidationError)
	}

	for _, want := range []string{
		"hotkeys.Primary+Shift+F12: __disabled__ has no default binding to disable",
		"hints.hotkeys.F12: __disabled__ has no default binding to disable",
	} {
		if !slices.Contains(result.Warnings, want) {
			t.Errorf("result.Warnings = %q, want it to contain %q", result.Warnings, want)
		}
	}
}

func TestLoadWithValidation_MovedLauncher(t *testing.T) {
	var defaultChord string

	for chord, actions := range config.DefaultConfig().Hotkeys.Bindings {
		if len(actions) == 1 && actions[0] == config.ModeNameHints {
			defaultChord = chord
		}
	}

	if defaultChord == "" {
		t.Skip("this platform ships no default hints launcher")
	}

	result, _ := loadWithObservedLogger(t, `
[hotkeys]
"Primary+Shift+F11" = "hints"
"`+defaultChord+`" = "__disabled__"
`, "")

	if result.ValidationError != nil {
		t.Fatalf("the config was refused: %v", result.ValidationError)
	}

	for _, warning := range result.Warnings {
		if strings.Contains(warning, defaultChord) {
			t.Errorf("result.Warnings contains %q, want no warning about the old chord", warning)
		}
	}
}

// unknownKeyWarning is the warning for a key no option reads.
func unknownKeyWarning(key string) string {
	return key + ": not a Neru option, so it does nothing"
}

// ADR 0002.
func TestLoadWithValidation_UnknownKeys(t *testing.T) {
	tests := []struct {
		name string
		toml string
		want []string
	}{
		{"top-level key", "bogus_key = 1", []string{"bogus_key"}},
		{"key in a section", "[hints]\nenabeld = true", []string{"hints.enabeld"}},
		{
			"key in a declared mode",
			"[modes.win]\nindicator = \"W\"\ntypo = 1",
			[]string{"modes.win.typo"},
		},
		{
			"key in an app_configs entry",
			"[[app_configs]]\nbundle_id = \"x\"\nbundle_idz = \"y\"",
			[]string{"app_configs.bundle_idz"},
		},
		{"table, reported once", "[foo]\na = 1\n[foo.bar]\nb = 2", []string{"foo"}},
		{
			"hotkeys table nothing reads",
			"[general.hotkeys]\n\"Primary+Shift+P\" = \"hints\"",
			[]string{"general.hotkeys"},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			result, _ := loadWithObservedLogger(t, testCase.toml, "")

			if result.ValidationError != nil {
				t.Fatalf("an unknown key was refused: %v", result.ValidationError)
			}

			want := make([]string, 0, len(testCase.want))
			for _, key := range testCase.want {
				want = append(want, unknownKeyWarning(key))
			}

			if !slices.Equal(result.Warnings, want) {
				t.Errorf("result.Warnings = %q, want %q", result.Warnings, want)
			}
		})
	}
}

func TestLoadWithValidation_HotkeyTables(t *testing.T) {
	result, _ := loadWithObservedLogger(t, `
[hotkeys]
"Primary+Shift+P" = "hints"

[hints.hotkeys]
"Shift+Q" = "idle"

[modes.win]
indicator = "W"

[modes.win.hotkeys]
"h" = "idle"
`, "")

	if result.ValidationError != nil {
		t.Fatalf("the hotkey tables were refused: %v", result.ValidationError)
	}

	for _, warning := range result.Warnings {
		if strings.Contains(warning, "not a Neru option") {
			t.Errorf("a hotkey table was reported as unknown: %q", warning)
		}
	}
}
