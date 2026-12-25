package loader_test

import (
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/config/loader"
)

// Options v2 removed, and what each refusal says.
var removedOptions = []struct {
	path string
	toml string
	want string
}{
	{
		path: "general.exec_shell",
		toml: "[general]\nexec_shell = \"/bin/zsh\"\n",
		want: "general.exec_shell was removed in v2, use general.shell instead",
	},
	{
		path: "general.exec_shell_args",
		toml: "[general]\nexec_shell_args = [\"-c\"]\n",
		want: "general.exec_shell_args was removed in v2, use general.shell instead",
	},
	{
		path: "hints.on_mission_control_activated",
		toml: "[hints]\non_mission_control_activated = \"idle\"\n",
		want: "hints.on_mission_control_activated was removed in v2, " +
			"use hooks.on_mission_control_activated instead",
	},
	{
		path: "hints.on_mission_control_deactivated",
		toml: "[hints]\non_mission_control_deactivated = [\"idle\"]\n",
		want: "hints.on_mission_control_deactivated was removed in v2, " +
			"use hooks.on_mission_control_deactivated instead",
	},
}

func TestLoadWithValidation_RemovedOption(t *testing.T) {
	for _, removed := range removedOptions {
		for _, inOverride := range []bool{false, true} {
			name, file, override := removed.path, removed.toml, ""
			if inOverride {
				name, file, override = name+" in the override file", "", removed.toml
			}

			t.Run(name, func(t *testing.T) {
				result, _ := loadWithObservedLogger(t, file, override)

				if result.ValidationError == nil {
					t.Fatal("LoadWithValidation() accepted a removed option")
				}

				message := result.ValidationError.Error()
				if !strings.Contains(message, removed.want) {
					t.Errorf("error = %q, want it to contain %q", message, removed.want)
				}

				if inOverride != strings.Contains(message, "override file") {
					t.Errorf("error = %q, naming the override file = %v", message, !inOverride)
				}
			})
		}
	}
}

func TestSetField_RemovedOption(t *testing.T) {
	for _, removed := range removedOptions {
		t.Run(removed.path, func(t *testing.T) {
			err := loader.SetField(config.DefaultConfig(), removed.path, "idle")
			if err == nil || !strings.Contains(err.Error(), removed.want) {
				t.Errorf("SetField() error = %v, want it to contain %q", err, removed.want)
			}
		})
	}
}
