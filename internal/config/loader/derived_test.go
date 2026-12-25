package loader_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/config/loader"
)

// testSurface is a surface no default palette uses, so a derived color with it
// came from the layer under test.
const (
	testSurface           = "#123456"
	testSurfaceBackground = "#F2123456"
)

// themeConfig returns a config file that sets only the light surface.
func themeConfig(surface string) string {
	return "[theme.light]\nsurface = \"" + surface + "\"\n"
}

// loadWithOverride writes the config file and override file, loads them, and
// returns the result.
func loadWithOverride(t *testing.T, base, override string) *config.LoadResult {
	t.Helper()

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.toml")

	err := os.WriteFile(configPath, []byte(base), 0o600)
	if err != nil {
		t.Fatalf("failed to write config: %v", err)
	}

	if override != "" {
		overridePath := loader.OverridePath(configPath)

		err := os.WriteFile(overridePath, []byte(override), 0o600)
		if err != nil {
			t.Fatalf("failed to write override: %v", err)
		}
	}

	service := loader.NewService(config.DefaultConfig(), configPath, zap.NewNop(), nil)

	result := service.LoadWithValidation(configPath)
	if result.ValidationError != nil {
		t.Fatalf("load failed: %v", result.ValidationError)
	}

	return result
}

func TestLoad_ThemeOverride(t *testing.T) {
	result := loadWithOverride(t, "[general]\nlog_level = \"info\"\n", themeConfig(testSurface))

	if got := result.Config.Theme.Light.Surface; got != testSurface {
		t.Fatalf("Theme.Light.Surface = %q, want %q", got, testSurface)
	}

	if got := result.Config.Hints.UI.BackgroundColor.Light; got != testSurfaceBackground {
		t.Errorf(
			"Hints.UI.BackgroundColor.Light = %q, want %q (derived from the override's surface)",
			got, testSurfaceBackground,
		)
	}
}

func TestLoad_Written(t *testing.T) {
	result := loadWithOverride(t, gridConfigWithCharacters(testGridChars), "")

	if result.Written == nil {
		t.Fatal("LoadResult.Written is nil")
	}

	if got := result.Written.Grid.RowLabels; got != "" {
		t.Errorf("Written.Grid.RowLabels = %q, want %q (nobody wrote labels)", got, "")
	}

	if got := result.Written.Hints.UI.BackgroundColor.Light; got != "" {
		t.Errorf(
			"Written.Hints.UI.BackgroundColor.Light = %q, want %q (nobody wrote a color)",
			got, "",
		)
	}

	if got := result.Config.Grid.RowLabels; got != testGridLabels {
		t.Errorf("Config.Grid.RowLabels = %q, want %q", got, testGridLabels)
	}
}

func TestApplyFieldChange_GridLabels(t *testing.T) {
	result := loadWithOverride(t, gridConfigWithCharacters(testGridChars), "")

	running, written, err := loader.ApplyFieldChange(
		result.Written,
		"grid.characters",
		testGridCharsAlt,
	)
	if err != nil {
		t.Fatalf("ApplyFieldChange failed: %v", err)
	}

	if got := running.Grid.RowLabels; got != testGridLabelsAlt {
		t.Errorf("Grid.RowLabels = %q, want %q", got, testGridLabelsAlt)
	}

	if got := running.Grid.ColLabels; got != testGridLabelsAlt {
		t.Errorf("Grid.ColLabels = %q, want %q", got, testGridLabelsAlt)
	}

	if got := written.Grid.RowLabels; got != "" {
		t.Errorf("Written.Grid.RowLabels = %q, want %q (still nobody wrote labels)", got, "")
	}
}

func TestApplyFieldChange_ThemeColors(t *testing.T) {
	result := loadWithOverride(t, "[general]\nlog_level = \"info\"\n", "")

	running, _, err := loader.ApplyFieldChange(result.Written, "theme.light.surface", testSurface)
	if err != nil {
		t.Fatalf("ApplyFieldChange failed: %v", err)
	}

	if got := running.Hints.UI.BackgroundColor.Light; got != testSurfaceBackground {
		t.Errorf(
			"Hints.UI.BackgroundColor.Light = %q, want %q",
			got, testSurfaceBackground,
		)
	}
}

func TestApplyFieldChange_DerivedField(t *testing.T) {
	result := loadWithOverride(t, gridConfigWithCharacters(testGridChars), "")

	running, written, err := loader.ApplyFieldChange(result.Written, "grid.row_labels", "xy")
	if err != nil {
		t.Fatalf("ApplyFieldChange failed: %v", err)
	}

	if got := running.Grid.RowLabels; got != "XY" {
		t.Errorf("Grid.RowLabels = %q, want %q", got, "XY")
	}

	if got := running.Grid.ColLabels; got != testGridLabels {
		t.Errorf("Grid.ColLabels = %q, want %q", got, testGridLabels)
	}

	if got := written.Grid.RowLabels; got != "xy" {
		t.Errorf("Written.Grid.RowLabels = %q, want %q (what was typed)", got, "xy")
	}
}

// `neru config set` can fail validation after applying, and the running config
// must stay as it was.
func TestApplyFieldChange_SourceUnchanged(t *testing.T) {
	result := loadWithOverride(t, gridConfigWithCharacters(testGridChars), "")

	_, _, err := loader.ApplyFieldChange(result.Written, "grid.characters", testGridCharsAlt)
	if err != nil {
		t.Fatalf("ApplyFieldChange failed: %v", err)
	}

	if got := result.Written.Grid.Characters; got != testGridChars {
		t.Errorf("source Written.Grid.Characters = %q, want %q", got, testGridChars)
	}
}

func TestApplyFieldChange_UnknownField(t *testing.T) {
	result := loadWithOverride(t, gridConfigWithCharacters(testGridChars), "")

	_, _, err := loader.ApplyFieldChange(result.Written, "grid.no_such_option", "1")
	if err == nil {
		t.Fatal("ApplyFieldChange accepted an unknown field")
	}
}

func TestLoad_ValidatesLayered(t *testing.T) {
	// grid.characters must not be blank while grid is enabled. The override
	// sets it.
	result := loadWithOverride(
		t,
		"[grid]\nenabled = true\ncharacters = \"\"\n",
		gridConfigWithCharacters(testGridChars),
	)

	if got := result.Config.Grid.Characters; got != testGridChars {
		t.Errorf("Grid.Characters = %q, want %q", got, testGridChars)
	}

	if got := result.Config.Grid.RowLabels; got != testGridLabels {
		t.Errorf("Grid.RowLabels = %q, want %q", got, testGridLabels)
	}
}

func TestApplyFieldChange_DisabledMode(t *testing.T) {
	// The binding comes from the file, since Linux ships no default launchers.
	contents := gridConfigWithCharacters(testGridChars) +
		"\n[hotkeys]\n\"Primary+Shift+G\" = \"grid\"\n"

	result := loadWithOverride(t, contents, "")

	if !hasLauncherFor(result.Config, config.ModeNameGrid) {
		t.Fatal("the loaded configuration has no grid launcher binding to drop")
	}

	off, offWritten, err := loader.ApplyFieldChange(result.Written, "grid.enabled", "false")
	if err != nil {
		t.Fatalf("ApplyFieldChange failed: %v", err)
	}

	if hasLauncherFor(off, config.ModeNameGrid) {
		t.Error("disabling grid left its launcher binding in the running configuration")
	}

	on, _, err := loader.ApplyFieldChange(offWritten, "grid.enabled", "true")
	if err != nil {
		t.Fatalf("ApplyFieldChange failed: %v", err)
	}

	if !hasLauncherFor(on, config.ModeNameGrid) {
		t.Error("re-enabling grid did not bring its launcher binding back")
	}
}

func TestLoad_DisabledModeLauncher(t *testing.T) {
	for _, mode := range []string{
		config.ModeNameHints,
		config.ModeNameGrid,
		config.ModeNameRecursiveGrid,
		config.ModeNameBisect,
		config.ModeNameMonitorSelect,
		config.ModeNameVim,
	} {
		t.Run(mode, func(t *testing.T) {
			contents := "[" + mode + "]\nenabled = false\n\n[hotkeys]\n\"Primary+Shift+X\" = \"" + mode + "\"\n"

			result := loadWithOverride(t, contents, "")

			if hasLauncherFor(result.Config, mode) {
				t.Errorf("a disabled %s kept its launcher binding", mode)
			}
		})
	}
}

// hasLauncherFor reports whether any global binding launches the named mode.
func hasLauncherFor(cfg *config.Config, mode string) bool {
	for _, actions := range cfg.Hotkeys.Bindings {
		if len(actions) == 1 && strings.Fields(actions[0])[0] == mode {
			return true
		}
	}

	return false
}
