//go:build integration && darwin

package overlay_test

import (
	"context"
	"os"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/logger"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// testThemeProvider is a simple ThemeProvider mock for integration tests.
type testThemeProvider struct {
	darkMode bool
}

func (t *testThemeProvider) IsDarkMode() bool {
	return t.darkMode
}

// requireDesktop skips unless the run opted into tests that drive the real
// desktop (cursor, keyboard, overlays). `just test-desktop` sets the variable.
// Plain `just test` leaves the machine alone.
func requireDesktop(t *testing.T) {
	t.Helper()

	if os.Getenv("NERU_DESKTOP_TESTS") == "" {
		t.Skip("skipping desktop-driving test; run `just test-desktop` to include it")
	}
}

func TestOverlayAdapterIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	requireDesktop(t)

	if os.Getenv("CI") != "" {
		t.Skip("Skipping overlay integration test in CI (no window server run loop)")
	}

	logger := logger.Get()
	manager := overlay.Init(logger)
	theme := &testThemeProvider{darkMode: false}
	styles := overlay.NewStyleResolver(manager, config.DefaultConfig(), theme, logger)

	adapter := overlay.NewAdapter(manager, styles, logger)

	ctx := context.Background()

	emptyHints := ports.HintsFrame{}

	t.Run("Refresh", func(t *testing.T) {
		refreshErr := adapter.Refresh(ctx)
		if refreshErr != nil {
			t.Errorf("Refresh() error = %v, want nil", refreshErr)
		}
	})

	t.Run("IsVisible tracks the frame on screen", func(t *testing.T) {
		// The mode handler reads IsVisible to decide whether an overlay still
		// needs tearing down.
		err := adapter.ClearFrame(ctx)
		if err != nil {
			t.Fatalf("ClearFrame() error = %v, want nil", err)
		}

		if adapter.IsVisible() {
			t.Fatal("IsVisible() = true after ClearFrame(), want false")
		}

		err = adapter.ShowFrame(ctx, emptyHints)
		if err != nil {
			t.Fatalf("ShowFrame() error = %v, want nil", err)
		}

		if !adapter.IsVisible() {
			t.Error("IsVisible() = false after ShowFrame(), want true")
		}

		err = adapter.ClearFrame(ctx)
		if err != nil {
			t.Fatalf("ClearFrame() error = %v, want nil", err)
		}

		if adapter.IsVisible() {
			t.Error("IsVisible() = true after ClearFrame(), want false")
		}
	})
}
