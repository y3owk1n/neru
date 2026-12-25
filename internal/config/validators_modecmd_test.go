package config_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/config"
)

// stepGridSearch loads but does nothing, since grid has no search.
const stepGridSearch = "grid --search"

func TestValidateModeCommands_Warns(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		breakIt func(*config.Config)
		want    []string
	}{
		{
			name: "flag the mode does not accept",
			breakIt: func(cfg *config.Config) {
				cfg.Hotkeys.Bindings = map[string][]string{"g": {stepGridSearch}}
			},
			want: []string{"hotkeys.g: grid does not accept --search"},
		},
		{
			name: "unmet flag dependency",
			breakIt: func(cfg *config.Config) {
				cfg.Hotkeys.Bindings = map[string][]string{"h": {"hints --repeat"}}
			},
			want: []string{"hotkeys.h: --repeat requires --action"},
		},
		{
			// Mode hotkey tables are read too.
			name: "a mode's own hotkey table",
			breakIt: func(cfg *config.Config) {
				cfg.Hints.Hotkeys["q"] = config.StringOrStringArray{stepGridSearch}
			},
			want: []string{"hints.hotkeys.q: grid does not accept --search"},
		},
		{
			name: "a macro body",
			breakIt: func(cfg *config.Config) {
				cfg.Macros = map[string]config.StringOrStringArray{
					"click": {stepGridSearch},
				}
			},
			want: []string{"macros.click: grid does not accept --search"},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cfg := config.DefaultConfig()
			testCase.breakIt(cfg)

			warnings := &config.Warnings{}

			err := cfg.ValidateWithWarnings(warnings, config.WrittenConfig{})
			if err != nil {
				t.Fatalf("ValidateWithWarnings() refused the configuration: %v", err)
			}

			if got := warnings.Messages(); !slices.Equal(got, testCase.want) {
				t.Errorf("warnings = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestValidateModeCommands_Unreadable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		step string
		want string
	}{
		{
			name: "mistyped flag",
			step: "hints --serach --action=bogus",
			want: "hotkeys.k: unknown flag: --serach",
		},
		{
			name: "unusable value",
			step: "hints --strategy=nonsense",
			want: "hotkeys.k: --strategy requires axtree, vision, contour, or segment",
		},
		{
			name: "action no mode can perform",
			step: "hints --action=move_mouse_relative",
			want: `hotkeys.k: "move_mouse_relative" cannot be used as a mode action`,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cfg := config.DefaultConfig()
			cfg.Hotkeys.Bindings = map[string][]string{"k": {testCase.step}}

			warnings := &config.Warnings{}

			err := cfg.ValidateWithWarnings(warnings, config.WrittenConfig{})
			if err == nil {
				t.Fatal("ValidateWithWarnings() accepted a binding that cannot run")
			}

			if got := err.Error(); !strings.Contains(got, testCase.want) {
				t.Errorf("error = %q, want it to contain %q", got, testCase.want)
			}

			if got := warnings.Messages(); len(got) > 0 {
				t.Errorf("warnings = %q, want none alongside a refusal", got)
			}
		})
	}
}

func TestValidateModeCommands_Placeholders(t *testing.T) {
	t.Parallel()

	cfg := config.DefaultConfig()
	cfg.Macros = map[string]config.StringOrStringArray{"click": {"hints --action $1"}}
	cfg.Hotkeys.Bindings = map[string][]string{"m": {"macro click left_click"}}

	warnings := &config.Warnings{}

	err := cfg.ValidateWithWarnings(warnings, config.WrittenConfig{})
	if err != nil {
		t.Fatalf("ValidateWithWarnings() refused a macro body: %v", err)
	}

	if got := warnings.Messages(); len(got) > 0 {
		t.Errorf("warnings = %q, want none", got)
	}
}

func TestValidateModeCommands_Defaults(t *testing.T) {
	t.Parallel()

	warnings := &config.Warnings{}

	err := config.DefaultConfig().ValidateWithWarnings(warnings, config.WrittenConfig{})
	if err != nil {
		t.Fatalf("ValidateWithWarnings() refused the defaults: %v", err)
	}

	if got := warnings.Messages(); len(got) > 0 {
		t.Errorf("warnings = %q, want none", got)
	}
}
