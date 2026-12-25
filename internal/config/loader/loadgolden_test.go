package loader_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/config/loader"
)

// loadCase is a named config file and optional override file.
type loadCase struct {
	name     string
	config   string
	override string
}

// loadSnapshot is what a case records.
type loadSnapshot struct {
	// Delta lists paths where the loaded config differs from loading an empty
	// file. Empty on refusal, which returns platform defaults.
	Delta []string `json:"delta"`

	// ValidationError is why the file was refused, empty when it loaded.
	ValidationError string `json:"validationError"`

	// Warnings are the load warnings, recorded beside the delta.
	Warnings []string `json:"warnings,omitempty"`
}

// fixedHotkeyDefaults is the binding set every case starts from. Platform
// defaults differ (Linux has none), so cases inject this one set.
func fixedHotkeyDefaults() *config.Config {
	cfg := config.DefaultConfig()
	cfg.Hotkeys.Bindings = map[string][]string{
		"Primary+Shift+Space": {config.ModeNameHints},
		"Primary+Shift+G":     {config.ModeNameGrid},
		"Primary+Shift+C":     {config.ModeNameRecursiveGrid},
		"Primary+Shift+B":     {config.ModeNameBisect},
		"Primary+Shift+S":     {config.ModeNameScroll},
	}

	return cfg
}

func loadCases() []loadCase {
	return []loadCase{
		{
			name:   "empty file falls back to defaults",
			config: "",
		},
		{
			name: "user hotkeys merge over the defaults",
			config: `
[hotkeys]
"Primary+Shift+K" = "hints"
`,
		},
		{
			name: "a hotkey naming a platform modifier is refused",
			config: `
[hotkeys]
"cmd+shift+k" = "hints"
`,
		},
		{
			name: "the disable sentinel removes a default binding",
			config: `
[hotkeys]
"Primary+Shift+Space" = "__disabled__"
`,
		},
		{
			name: "an empty hotkeys section clears every binding",
			config: `
[hotkeys]
`,
		},
		{
			// Two actions, so the launcher rebind rule doesn't fire and only
			// case folding is tested.
			name: "a differently cased hotkey replaces the default it matches",
			config: `
[hotkeys]
"Primary+Shift+g" = ["grid", "hints"]
`,
		},
		{
			// A mode launched from a new chord drops its default launcher.
			name: "rebinding a mode launcher replaces its default",
			config: `
[hotkeys]
"Primary+Alt+G" = "grid"
`,
		},
		{
			name: "rebinding a mode launcher with flags replaces its default",
			config: `
[hotkeys]
"Primary+Alt+X" = "recursive_grid --cursor-selection-mode hold"
`,
		},
		{
			// A sequence is not a launcher, so the default stays.
			name: "a multi-action binding keeps the default launcher",
			config: `
[hotkeys]
"Primary+Alt+T" = ["action save_cursor_pos", "hints"]
`,
		},
		{
			name: "disabling a mode removes its default launcher",
			config: `
[hints]
enabled = false
`,
		},
		{
			name: "disabling several modes removes each default launcher",
			config: `
[hints]
enabled = false

[grid]
enabled = false
`,
		},
		{
			// A disabled mode's launcher chord is free to rebind.
			name: "a disabled modes launcher chord can be rebound",
			config: `
[hints]
enabled = false

[hotkeys]
"Primary+Shift+Space" = "grid"
`,
		},
		{
			name: "a mode app config decodes string and array hotkeys",
			config: `
[[hints.app_configs]]
bundle_id = "com.apple.Safari"

[hints.app_configs.hotkeys]
"Return" = ["action left_click", "hints"]
"Shift+L" = "__disabled__"
`,
		},
		{
			name: "a scroll app config overrides its steps",
			config: `
[[scroll.app_configs]]
bundle_id = "com.apple.Safari"
scroll_step = 25
scroll_step_half = 200
scroll_step_full = 1000

[scroll.app_configs.hotkeys]
"Return" = ["action scroll_down"]
"k" = "__disabled__"
`,
		},
		{
			name: "a hotkeys section may carry an app_configs table",
			config: `
[hotkeys]
"Primary+Shift+P" = "hints"
[[hotkeys.app_configs]]
bundle_id = "com.apple.Safari"
`,
		},
		{
			name: "per-mode hotkeys merge over the mode defaults",
			config: `
[hints.hotkeys]
"j" = "action move_mouse_relative --dx=0 --dy=10"
`,
		},
		{
			// The default is spelled "Escape". This must replace it, not add a
			// second binding that never fires.
			name: "a differently cased mode hotkey replaces its default",
			config: `
[hints.hotkeys]
"escape" = "idle"
`,
		},
		{
			name: "an empty mode hotkeys section clears that modes bindings",
			config: `
[hints.hotkeys]
`,
		},
		{
			name: "a mode section overrides scalar settings",
			config: `
[hints.ui]
font_size = 42
`,
		},
		{
			// Per-app hints settings live under [[hints.app_configs]]. A hints
			// table under the global [[app_configs]] is unread and warns.
			name: "a hints table under a global app config is reported",
			config: `
[[app_configs]]
bundle_id = "com.apple.Safari"
[app_configs.hints.ui]
font_size = 21
`,
		},
		{
			// The binding still works without the flag, so it loads and warns.
			name: "a binding with an inert flag loads and warns",
			config: `
[hotkeys]
"Primary+Shift+K" = "grid --search"
"Primary+Shift+J" = "hints --repeat"
`,
		},
		{
			// An unknown flag is refused like an unknown command.
			name: "a binding with an unknown flag is refused",
			config: `
[hotkeys]
"Primary+Shift+K" = "hints --serach --action=bogus"
`,
		},
		{
			name: "the override file wins over the config file",
			config: `
[hints.ui]
font_size = 10
`,
			override: `
[hints.ui]
font_size = 30
`,
		},
	}
}

// loadConfigFor writes a case to disk and loads it the way the daemon does.
func loadConfigFor(t *testing.T, testCase loadCase) *config.LoadResult {
	t.Helper()

	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")

	writeErr := os.WriteFile(path, []byte(testCase.config), 0o600)
	if writeErr != nil {
		t.Fatalf("WriteFile: %v", writeErr)
	}

	if testCase.override != "" {
		overrideErr := os.WriteFile(
			filepath.Join(dir, "config.override.toml"),
			[]byte(testCase.override),
			0o600,
		)
		if overrideErr != nil {
			t.Fatalf("WriteFile override: %v", overrideErr)
		}
	}

	// WithDefaults injects the hotkey defaults. NewService's first argument is
	// the active config.
	service := loader.NewService(nil, path, zap.NewNop(), nil).
		WithDefaults(fixedHotkeyDefaults())

	result := service.LoadWithValidation(path)
	if result == nil || result.Config == nil {
		t.Fatalf("LoadWithValidation returned no config")
	}

	return result
}

// flattenConfig maps each leaf path of cfg to its encoded value.
func flattenConfig(t *testing.T, cfg *config.Config) map[string]string {
	t.Helper()

	encoded, marshalErr := json.Marshal(cfg)
	if marshalErr != nil {
		t.Fatalf("Marshal: %v", marshalErr)
	}

	var tree any

	unmarshalErr := json.Unmarshal(encoded, &tree)
	if unmarshalErr != nil {
		t.Fatalf("Unmarshal: %v", unmarshalErr)
	}

	flat := make(map[string]string)
	flattenInto("", tree, flat)

	return flat
}

// flattenInto walks a decoded config, recording each leaf under its path.
func flattenInto(prefix string, value any, out map[string]string) {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			flattenInto(prefix+"."+key, child, out)
		}
	case []any:
		for index, child := range typed {
			flattenInto(fmt.Sprintf("%s[%d]", prefix, index), child, out)
		}
	default:
		// JSON leaves are string, number, bool or nil, which always re-encode.
		encoded, encodeErr := json.Marshal(value)
		if encodeErr != nil {
			out[prefix] = "<unencodable>"

			return
		}

		out[prefix] = string(encoded)
	}
}

// configDelta lists every path at which loaded differs from baseline.
func configDelta(t *testing.T, baseline, loaded *config.Config) []string {
	t.Helper()

	before := flattenConfig(t, baseline)
	after := flattenConfig(t, loaded)

	lines := []string{}

	for path, value := range after {
		previous, existed := before[path]

		switch {
		case !existed:
			lines = append(lines, "+ "+path+" = "+value)
		case previous != value:
			lines = append(lines, "~ "+path+": "+previous+" -> "+value)
		}
	}

	for path, value := range before {
		_, exists := after[path]
		if !exists {
			lines = append(lines, "- "+path+" = "+value)
		}
	}

	sort.Strings(lines)

	return lines
}

// Records a delta because defaults vary by machine. Set UPDATE_GOLDEN=1 to
// re-record.
func TestLoadWithValidation_Snapshot(t *testing.T) {
	baseline := loadConfigFor(t, loadCase{name: "baseline"})
	if baseline.ValidationError != nil {
		t.Fatalf("the baseline config was refused: %v", baseline.ValidationError)
	}

	for _, testCase := range loadCases() {
		t.Run(testCase.name, func(t *testing.T) {
			result := loadConfigFor(t, testCase)

			snapshot := loadSnapshot{Delta: []string{}}
			if result.ValidationError != nil {
				snapshot.ValidationError = result.ValidationError.Error()
			} else {
				snapshot.Delta = configDelta(t, baseline.Config, result.Config)
				snapshot.Warnings = result.Warnings
			}

			encoded, marshalErr := json.MarshalIndent(snapshot, "", "  ")
			if marshalErr != nil {
				t.Fatalf("MarshalIndent: %v", marshalErr)
			}

			golden := filepath.Join("testdata", "load", testCase.name+".json")

			if os.Getenv("UPDATE_GOLDEN") != "" {
				mkdirErr := os.MkdirAll(filepath.Dir(golden), 0o750)
				if mkdirErr != nil {
					t.Fatalf("MkdirAll: %v", mkdirErr)
				}

				writeErr := os.WriteFile(golden, encoded, 0o600)
				if writeErr != nil {
					t.Fatalf("WriteFile golden: %v", writeErr)
				}

				return
			}

			want, readErr := os.ReadFile(golden)
			if readErr != nil {
				t.Fatalf("ReadFile golden (run with UPDATE_GOLDEN=1 to record): %v", readErr)
			}

			if string(encoded) != string(want) {
				t.Errorf("loaded config differs from %s\n got: %s\nwant: %s",
					golden,
					strings.TrimSpace(string(encoded)),
					strings.TrimSpace(string(want)))
			}
		})
	}
}
