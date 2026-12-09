package config_test

import (
	"strings"
	"testing"

	"github.com/y3owk1n/neru/internal/config"
)

// Linux named Shift chords by the typed character until key names left Shift
// out. Such a chord still loads, with a warning that names the key's spelling.
func TestValidateWithWarnings_ShiftedChord(t *testing.T) {
	t.Parallel()

	tests := []struct {
		chord    string
		warnings int
	}{
		{chord: "Shift+:", warnings: 1},
		{chord: "Ctrl+Shift+?", warnings: 1},
		{chord: "Shift+;", warnings: 0},
		{chord: "Ctrl+:", warnings: 0},
	}

	for _, test := range tests {
		t.Run(test.chord, func(t *testing.T) {
			t.Parallel()

			cfg := config.DefaultConfig()
			cfg.Hotkeys.Bindings = map[string][]string{test.chord: {testActionLeftClick}}

			var warnings config.Warnings

			err := cfg.ValidateWithWarnings(&warnings, config.WrittenConfig{})
			if err != nil {
				t.Fatalf("ValidateWithWarnings() error = %v", err)
			}

			var shifted []string

			for _, message := range warnings.Messages() {
				if strings.HasPrefix(message, "hotkeys."+test.chord+":") {
					shifted = append(shifted, message)
				}
			}

			if len(shifted) != test.warnings {
				t.Errorf("warnings = %q, want %d for %s", shifted, test.warnings, test.chord)
			}
		})
	}
}
