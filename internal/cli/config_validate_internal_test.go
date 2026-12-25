package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestRunConfigValidate(t *testing.T) {
	tests := []struct {
		name      string
		config    string
		wantErr   bool
		wantLines []string
	}{
		{
			name:      "a clean configuration says only that it is valid",
			config:    "[hotkeys]\n\"Primary+Shift+K\" = \"hints --action left_click\"\n",
			wantLines: []string{"Configuration is valid"},
		},
		{
			name:   "an inert flag is named and the configuration still loads",
			config: "[hotkeys]\n\"Primary+Shift+K\" = \"grid --search\"\n",
			wantLines: []string{
				"Configuration is valid, with warnings:",
				"hotkeys.Primary+Shift+K: grid does not accept --search",
			},
		},
		{
			name:    "a removed key is refused and names its replacement",
			config:  "[general]\nexec_shell = \"/bin/zsh\"\n",
			wantErr: true,
			wantLines: []string{
				"general.exec_shell was removed in v2, use general.shell instead",
			},
		},
		{
			name:      "an unknown flag is refused",
			config:    "[hotkeys]\n\"Primary+Shift+K\" = \"hints --serach\"\n",
			wantErr:   true,
			wantLines: []string{"unknown flag: --serach"},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.toml")

			writeErr := os.WriteFile(path, []byte(testCase.config), 0o600)
			if writeErr != nil {
				t.Fatalf("WriteFile: %v", writeErr)
			}

			// The command reads the global --config flag, restored after the test.
			previous := configPath
			configPath = path

			defer func() { configPath = previous }()

			out := &bytes.Buffer{}
			cmd := &cobra.Command{}
			cmd.SetOut(out)
			cmd.SetErr(out)

			err := runConfigValidate(cmd)
			if (err != nil) != testCase.wantErr {
				t.Fatalf("runConfigValidate() error = %v, wantErr = %v", err, testCase.wantErr)
			}

			for _, line := range testCase.wantLines {
				if !strings.Contains(out.String(), line) {
					t.Errorf("output = %q, want it to contain %q", out.String(), line)
				}
			}
		})
	}
}
