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
		wantDelayMs int
	}{
		{"defaults", "", true, 150},
		{"delay set", "[hints.auto_refresh]\nmin_refresh_delay_ms = 300\n", true, 300},
		{"switched off", "[hints.auto_refresh]\nenabled = false\n", false, 150},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			result := loadHintsConfig(t, testCase.body)
			if result.ValidationError != nil {
				t.Fatalf("load failed: %v", result.ValidationError)
			}

			autoRefresh := result.Config.Hints.AutoRefresh
			if autoRefresh.Enabled != testCase.wantEnabled ||
				autoRefresh.MinRefreshDelayMs != testCase.wantDelayMs {
				t.Fatalf("auto_refresh = {enabled %t, min_refresh_delay_ms %d}, want {%t, %d}",
					autoRefresh.Enabled, autoRefresh.MinRefreshDelayMs,
					testCase.wantEnabled, testCase.wantDelayMs)
			}
		})
	}
}

func TestLoadWithValidation_RefusesANegativeHintsRefreshDelay(t *testing.T) {
	result := loadHintsConfig(t, "[hints.auto_refresh]\nmin_refresh_delay_ms = -1\n")
	if result.ValidationError == nil {
		t.Fatal("a negative min_refresh_delay_ms loaded, want it refused")
	}
}
