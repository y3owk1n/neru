package config_test

import (
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/config"
)

func TestConfig_ValidateShiftedChords(t *testing.T) {
	t.Parallel()

	steps := config.StringOrStringArray{testActionLeftClick}

	tests := []struct {
		name  string
		build func(cfg *config.Config)
		want  string
	}{
		{
			name: "global hotkey",
			build: func(cfg *config.Config) {
				cfg.Hotkeys.Bindings = map[string][]string{"Ctrl+Shift+?": steps}
			},
			want: "Name the key instead, Ctrl+Shift+/ on a US layout",
		},
		{
			name: "mode hotkey",
			build: func(cfg *config.Config) {
				cfg.Scroll.Hotkeys = map[string]config.StringOrStringArray{"Shift+:": steps}
			},
			want: "Name the key instead, Shift+; on a US layout",
		},
		{
			name: "left Shift",
			build: func(cfg *config.Config) {
				cfg.Scroll.Hotkeys = map[string]config.StringOrStringArray{"LeftShift+:": steps}
			},
			want: "Name the key instead, LeftShift+; on a US layout",
		},
		{
			name: "right Shift",
			build: func(cfg *config.Config) {
				cfg.Hotkeys.Bindings = map[string][]string{"Ctrl+RightShift+?": steps}
			},
			want: "Name the key instead, Ctrl+RightShift+/ on a US layout",
		},
		{
			name: "passthrough blacklist",
			build: func(cfg *config.Config) {
				cfg.General.PassthroughUnboundedKeysBlacklist = []string{"Cmd+Shift+{"}
			},
			want: "Name the key instead, Cmd+Shift+[ on a US layout",
		},
		{
			name: "the key's own name",
			build: func(cfg *config.Config) {
				cfg.Hotkeys.Bindings = map[string][]string{"Shift+;": steps}
			},
		},
		{
			name: "a symbol without Shift",
			build: func(cfg *config.Config) {
				cfg.Hotkeys.Bindings = map[string][]string{"Ctrl+:": steps}
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cfg := config.DefaultConfig()
			test.build(cfg)

			err := cfg.Validate()
			if test.want == "" {
				if err != nil {
					t.Fatalf("Validate() error = %v, want nil", err)
				}

				return
			}

			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("Validate() error = %v, want it to contain %q", err, test.want)
			}
		})
	}
}
