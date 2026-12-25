package config_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/configs"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/config/loader"
)

func TestExampleConfigs_Validate(t *testing.T) {
	for _, name := range configs.ShippedExamples {
		path := filepath.Join("..", "..", "configs", name)

		t.Run(name, func(t *testing.T) {
			svc := loader.NewService(config.DefaultConfig(), path, zap.NewNop(), nil)

			result := svc.LoadWithValidation(path)
			if result.ValidationError != nil {
				t.Fatalf("%s failed validation: %v", path, result.ValidationError)
			}

			// A config that enables hints must select something here.
			if !result.Config.Hints.Enabled {
				return
			}

			if len(result.Config.Hints.ResolvedClickableRoles()) == 0 {
				t.Errorf(
					"%s enables hints but resolves to no clickable role on %s",
					path, runtime.GOOS,
				)
			}
		})
	}
}

func TestCrossPlatformConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")

	// Every entry belongs to a platform that is not this one.
	foreign := map[string]string{
		goosDarwin: `["atspi:push button", "uia:Button"]`,
		"linux":    `["ax:AXButton", "uia:Button"]`,
		"windows":  `["ax:AXButton", "atspi:push button"]`,
	}[runtime.GOOS]

	if foreign == "" {
		t.Skipf("no foreign role set defined for %s", runtime.GOOS)
	}

	contents := `
[hints]
enabled = true
hint_characters = "asdf"
clickable_roles = ` + foreign + `
`

	err := os.WriteFile(path, []byte(contents), 0o600)
	if err != nil {
		t.Fatalf("failed to write config: %v", err)
	}

	svc := loader.NewService(config.DefaultConfig(), path, zap.NewNop(), nil)

	result := svc.LoadWithValidation(path)
	if result.ValidationError != nil {
		t.Fatalf(
			"a config of other platforms' roles must still load, got: %v",
			result.ValidationError,
		)
	}

	if roles := result.Config.Hints.ResolvedClickableRoles(); len(roles) != 0 {
		t.Errorf("ResolvedClickableRoles() = %v, want none to apply on %s", roles, runtime.GOOS)
	}
}
