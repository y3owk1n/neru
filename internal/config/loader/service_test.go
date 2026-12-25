package loader_test

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/config/loader"
)

func TestService_Update(t *testing.T) {
	const path = "/tmp/config.toml"

	service := loader.NewService(config.DefaultConfig(), path, zap.NewNop(), nil)

	if got := service.Path(); got != path {
		t.Errorf("Path() = %q, want %q", got, path)
	}

	newConfig := config.DefaultConfig()
	newConfig.Hints.HintCharacters = "xyz"

	updateErr := service.Update(newConfig, newConfig)
	if updateErr != nil {
		t.Fatalf("Update() failed: %v", updateErr)
	}

	if service.Get().Hints.HintCharacters != "xyz" {
		t.Error("Update() did not update config")
	}

	invalidConfig := config.DefaultConfig()
	invalidConfig.Hints.Enabled = true
	invalidConfig.Hints.HintCharacters = "a" // Invalid

	updateErr = service.Update(invalidConfig, invalidConfig)
	if updateErr == nil {
		t.Error("Update() should fail with invalid config")
	}

	if service.Get().Hints.HintCharacters == "a" {
		t.Error("Update() updated config despite validation error")
	}

	updateErr = service.Update(nil, nil)
	if updateErr == nil {
		t.Error("Update(nil) should be refused")
	}

	if service.Get() != newConfig {
		t.Error("Update(nil) replaced the running config")
	}
}

func TestService_Watch(t *testing.T) {
	service := loader.NewService(config.DefaultConfig(), "", zap.NewNop(), nil)
	ctx := t.Context()

	channel := service.Watch(ctx)

	select {
	case config := <-channel:
		if config == nil {
			t.Error("Watch channel received nil config")
		}
	case <-time.After(100 * time.Millisecond):
		t.Error("Watch channel did not receive initial config")
	}

	newConfig := config.DefaultConfig()
	newConfig.Hints.HintCharacters = "abc"
	_ = service.Update(newConfig, newConfig)

	select {
	case config := <-channel:
		if config.Hints.HintCharacters != "abc" {
			t.Error("Watch channel received incorrect update")
		}
	case <-time.After(100 * time.Millisecond):
		t.Error("Watch channel did not receive update")
	}
}

func TestService_Replace(t *testing.T) {
	t.Parallel()

	service := loader.NewService(config.DefaultConfig(), "", zap.NewNop(), nil)
	ctx := t.Context()

	watchCh := service.Watch(ctx)

	// Drain the initial notification. Bounded so a missing one fails the test
	// and doesn't hang the binary.
	select {
	case <-watchCh:
	case <-time.After(5 * time.Second):
		t.Fatal("Watch() never delivered its initial notification")
	}

	modified := config.DefaultConfig()
	modified.Hints.HintCharacters = "replaced"
	service.Replace(modified, modified)

	// Config should be updated.
	if got := service.Get().Hints.HintCharacters; got != "replaced" {
		t.Errorf("Replace() did not update config: got %q, want %q", got, "replaced")
	}

	// Replace should NOT send a watcher notification.
	select {
	case <-watchCh:
		t.Error("Replace() sent unexpected watcher notification")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestService_AnimationUpdate(t *testing.T) {
	t.Parallel()

	service := loader.NewService(config.DefaultConfig(), "", zap.NewNop(), nil)
	source := service.Animation

	updated := config.DefaultConfig()
	updated.SmoothCursor.MoveMouseEnabled = true
	updated.SmoothCursor.Steps = 7
	updated.SmoothScroll.Enabled = true
	updated.SmoothScroll.MaxDuration = 90

	err := service.Update(updated, updated)
	if err != nil {
		t.Fatalf("Update() failed: %v", err)
	}

	got, found := source()
	if !found {
		t.Fatal("Animation() reported no settings after Update()")
	}

	if !got.Cursor.MoveMouseEnabled || got.Cursor.Steps != 7 {
		t.Errorf("Animation().Cursor = %+v, want move_mouse_enabled and steps 7", got.Cursor)
	}

	if !got.Scroll.Enabled || got.Scroll.MaxDuration != 90 {
		t.Errorf("Animation().Scroll = %+v, want enabled and max_duration 90", got.Scroll)
	}
}

func TestService_AnimationNoConfig(t *testing.T) {
	t.Parallel()

	service := loader.NewService(config.DefaultConfig(), "", zap.NewNop(), nil)
	service.Replace(nil, nil)

	_, found := service.Animation()
	if found {
		t.Error("Animation() reported settings with no configuration loaded")
	}
}

// concurrencyProbeChars is written last. The final read shows updates still
// apply.
const concurrencyProbeChars = "xyz"

func TestService_Concurrency(t *testing.T) {
	service := loader.NewService(config.DefaultConfig(), "", zap.NewNop(), nil)

	var waitGroup sync.WaitGroup

	// Concurrent reads
	for range 100 {
		waitGroup.Go(func() {
			_ = service.Get()
		})
	}

	// Concurrent updates
	for idx := range 100 {
		waitGroup.Add(1)

		go func(id int) {
			defer waitGroup.Done()

			cfg := config.DefaultConfig()
			if id%2 == 0 {
				cfg.Hints.HintCharacters = "even"
			} else {
				cfg.Hints.HintCharacters = "odd"
			}

			_ = service.Update(cfg, cfg)
		}(idx)
	}

	waitGroup.Wait()

	// The race detector is the main check. These asserts keep the test useful
	// without -race.
	settled := service.Get()
	if settled == nil {
		t.Fatal("Get() returned nil after concurrent updates")
	}

	final := config.DefaultConfig()
	final.Hints.HintCharacters = concurrencyProbeChars

	err := service.Update(final, final)
	if err != nil {
		t.Fatalf("Update() after concurrent access error = %v, want nil", err)
	}

	if got := service.Get().Hints.HintCharacters; got != concurrencyProbeChars {
		t.Errorf("Get().Hints.HintCharacters = %q, want %q", got, concurrencyProbeChars)
	}
}

func writeTempToml(t *testing.T, content string) string {
	t.Helper()

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.toml")

	writeFileErr := os.WriteFile(configPath, []byte(content), 0o644)
	if writeFileErr != nil {
		t.Fatalf("Failed to write temp config: %v", writeFileErr)
	}

	return configPath
}

func TestService_AppDuplicateHotkeys(t *testing.T) {
	service := loader.NewService(config.DefaultConfig(), "", zap.NewNop(), nil)

	tests := []struct {
		name    string
		toml    string
		wantErr bool
	}{
		{
			name: "root app_configs duplicate normalized hotkeys",
			toml: `
[[app_configs]]
bundle_id = "com.example.app"
[app_configs.hotkeys]
"Ctrl+Alt+K" = "hints"
"Ctrl+Alt+k" = "grid"
`,
			wantErr: true,
		},
		{
			name: "hints app_configs duplicate normalized hotkeys",
			toml: `
[hints]
enabled = true
hint_characters = "asdf"
clickable_roles = ["AXButton"]

[[hints.app_configs]]
bundle_id = "com.example.app"
[hints.app_configs.hotkeys]
"Ctrl+Alt+K" = "action left_click"
"Ctrl+Alt+k" = "action right_click"
`,
			wantErr: true,
		},
		{
			name: "valid root app_configs no duplicates",
			toml: `
[[app_configs]]
bundle_id = "com.example.app"
[app_configs.hotkeys]
"Ctrl+Alt+K" = "hints"
"Ctrl+Shift+L" = "grid"
`,
			wantErr: false,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			configPath := writeTempToml(t, testCase.toml)
			result := service.LoadWithValidation(configPath)

			if testCase.wantErr {
				if result.ValidationError == nil {
					t.Error("LoadWithValidation() expected ValidationError, got nil")
				} else if errMsg := result.ValidationError.Error(); !strings.Contains(errMsg, "duplicate bindings") &&
					!strings.Contains(errMsg, "duplicate normalized") {
					t.Errorf(
						"LoadWithValidation() error = %q, want error containing 'duplicate bindings'",
						errMsg,
					)
				}
			}

			if !testCase.wantErr && result.ValidationError != nil {
				t.Errorf(
					"LoadWithValidation() unexpected ValidationError: %v",
					result.ValidationError,
				)
			}
		})
	}
}
