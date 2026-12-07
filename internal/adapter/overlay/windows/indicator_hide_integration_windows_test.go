//go:build integration && windows

package windows

import (
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/overlay/manager"
	winplatform "github.com/y3owk1n/neru/internal/adapter/platform/windows"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/ports"
)

// TestWindowsOverlayManager_HideIndicator_TakesTheBadgeWindowDown pins that
// hiding an indicator through the port takes its badge window off the screen.
// The render components are stubs on Windows, and the badge windows belong to
// this manager, so the hide the poller sends when a sticky modifier is released
// used to reach nothing, and the badge stayed up until the mode exited.
func TestWindowsOverlayManager_HideIndicator_TakesTheBadgeWindowDown(t *testing.T) {
	overlayManager := &Manager{Base: manager.NewBase(zap.NewNop()), logger: zap.NewNop()}

	cfg := config.DefaultConfig()
	cfg.ModeIndicator.Hints.Enabled = true

	_, err := overlayManager.BuildComponents(cfg, fixedTheme(false))
	if err != nil {
		t.Fatalf("BuildComponents() error = %v", err)
	}

	t.Cleanup(overlayManager.Destroy)

	overlayManager.SwitchTo(manager.ModeHints)

	tests := []struct {
		name      string
		indicator ports.Indicator
		draw      func()
		window    func() *winplatform.OverlayWindow
	}{
		{
			name:      "sticky modifiers",
			indicator: ports.StickyModifiersIndicator,
			draw:      func() { overlayManager.DrawStickyModifiersIndicator(200, 200, "⇧") },
			window:    func() *winplatform.OverlayWindow { return overlayManager.stickyWin },
		},
		{
			name:      "mode",
			indicator: ports.ModeIndicator,
			draw:      func() { overlayManager.DrawModeIndicator(200, 260) },
			window:    func() *winplatform.OverlayWindow { return overlayManager.indicatorWin },
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			test.draw()

			window := test.window()
			if window == nil || !window.Healthy() {
				t.Skip("skipping: the badge window needs an interactive desktop")
			}

			if !window.Visible() {
				t.Fatal("badge window not visible after the draw")
			}

			overlayManager.HideIndicator(test.indicator)

			if window.Visible() {
				t.Error("badge window still visible after HideIndicator")
			}
		})
	}
}
