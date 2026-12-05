package loader_test

import (
	"os"
	"path/filepath"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/config/loader"
)

// loadHintsConfig writes body as the whole config file and loads it.
func loadHintsConfig(t *testing.T, body string) *config.LoadResult {
	t.Helper()

	configPath := filepath.Join(t.TempDir(), "config.toml")

	err := os.WriteFile(configPath, []byte(body), 0o600)
	if err != nil {
		t.Fatalf("failed to write config: %v", err)
	}

	service := loader.NewService(config.DefaultConfig(), configPath, zap.NewNop(), nil)

	return service.LoadWithValidation(configPath)
}

func TestLoadWithValidation_ReadsTheHintsAutoRefreshSection(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		wantEnabled bool
	}{
		{"defaults", "", false},
		{"switched on", "[hints.auto_refresh]\nenabled = true\n", true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			result := loadHintsConfig(t, testCase.body)
			if result.ValidationError != nil {
				t.Fatalf("load failed: %v", result.ValidationError)
			}

			if got := result.Config.Hints.AutoRefresh.Enabled; got != testCase.wantEnabled {
				t.Fatalf("auto_refresh.enabled = %t, want %t", got, testCase.wantEnabled)
			}
		})
	}
}
