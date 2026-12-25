//go:build darwin

package darwin_test

import (
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/darwin"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
	"github.com/y3owk1n/neru/v2/internal/config"
)

// Uses a zero Manager because Init is a process-wide singleton that creates a
// real NSWindow.
func TestManager_NoWindowHeadless(t *testing.T) {
	tests := map[string]*darwin.Manager{
		"no window created": {},
		"nil manager":       nil,
	}

	for name, mgr := range tests {
		t.Run(name, func(t *testing.T) {
			var overlayManager manager.Interface = mgr

			reporter, ok := overlayManager.(manager.HeadlessReporter)
			if !ok {
				t.Fatal("the darwin manager does not implement HeadlessReporter")
			}

			if !reporter.Headless() {
				t.Error("Headless() = false; there is no window for an overlay to draw on")
			}

			// A build against the missing window would crash on the first cgo call.
			built, err := overlayManager.BuildComponents(config.DefaultConfig(), nil)
			if err != nil {
				t.Fatalf("BuildComponents() error = %v, want nil", err)
			}

			if built != (manager.Components{}) {
				t.Errorf(
					"BuildComponents() = %+v, want nothing built: the manager declared itself headless",
					built,
				)
			}

			// neru doctor reads this. A window that never came up must not report a
			// working overlay.
			if capability := mgr.OverlayCapabilities(); capability.Supported() {
				t.Errorf(
					"OverlayCapabilities() = %+v, want it unsupported without a window",
					capability,
				)
			}
		})
	}
}
