package loader_test

import (
	"os"
	"path/filepath"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/config/loader"
)

// testGridChars is the character set the fixtures configure. testGridLabels
// are the labels a grid built from it gets.
const (
	testGridChars  = "asdf"
	testGridLabels = "ASDF"
	// Second set, for tests that change characters and expect labels to follow.
	testGridCharsAlt  = "qwer"
	testGridLabelsAlt = "QWER"
)

// gridConfigWithCharacters returns a config file that sets only
// grid.characters.
func gridConfigWithCharacters(characters string) string {
	return "[grid]\nenabled = true\ncharacters = \"" + characters + "\"\n"
}

func TestReloadReresolvesGridLabels(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.toml")

	writeErr := os.WriteFile(configPath, []byte(gridConfigWithCharacters(testGridChars)), 0o600)
	if writeErr != nil {
		t.Fatalf("failed to write config: %v", writeErr)
	}

	service := loader.NewService(config.DefaultConfig(), configPath, zap.NewNop(), nil)

	first := service.LoadWithValidation(configPath)
	if first.ValidationError != nil {
		t.Fatalf("first load failed: %v", first.ValidationError)
	}

	if first.Config.Grid.RowLabels != testGridLabels {
		t.Fatalf("Grid.RowLabels = %q, want %q", first.Config.Grid.RowLabels, testGridLabels)
	}

	rewriteErr := os.WriteFile(
		configPath,
		[]byte(gridConfigWithCharacters(testGridCharsAlt)),
		0o600,
	)
	if rewriteErr != nil {
		t.Fatalf("failed to rewrite config: %v", rewriteErr)
	}

	second := service.LoadWithValidation(configPath)
	if second.ValidationError != nil {
		t.Fatalf("second load failed: %v", second.ValidationError)
	}

	if second.Config.Grid.RowLabels != testGridLabelsAlt {
		t.Errorf(
			"after reload Grid.RowLabels = %q, want %q",
			second.Config.Grid.RowLabels, testGridLabelsAlt,
		)
	}

	if second.Config.Grid.ColLabels != testGridLabelsAlt {
		t.Errorf(
			"after reload Grid.ColLabels = %q, want %q",
			second.Config.Grid.ColLabels, testGridLabelsAlt,
		)
	}
}

func TestLoad_GridLabelsOverride(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.toml")
	overridePath := loader.OverridePath(configPath)

	writeErr := os.WriteFile(configPath, []byte(gridConfigWithCharacters(testGridChars)), 0o600)
	if writeErr != nil {
		t.Fatalf("failed to write config: %v", writeErr)
	}

	overrideErr := os.WriteFile(
		overridePath,
		[]byte(gridConfigWithCharacters("zxcv")),
		0o600,
	)
	if overrideErr != nil {
		t.Fatalf("failed to write override: %v", overrideErr)
	}

	service := loader.NewService(config.DefaultConfig(), configPath, zap.NewNop(), nil)

	result := service.LoadWithValidation(configPath)
	if result.ValidationError != nil {
		t.Fatalf("load failed: %v", result.ValidationError)
	}

	if result.Config.Grid.RowLabels != "ZXCV" {
		t.Errorf(
			"Grid.RowLabels = %q, want %q (the override's characters)",
			result.Config.Grid.RowLabels, "ZXCV",
		)
	}
}
