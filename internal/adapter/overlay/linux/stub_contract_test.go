//go:build linux

package linux

import (
	"image"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/grid"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/hints"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/recursivegrid"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// noBackendManager returns a Manager in the state a session with no usable
// display server produces.
func noBackendManager() *Manager {
	return &Manager{}
}

// A zero Manager has no backend. Init() is avoided because it is a process-wide
// singleton that probes for a display.
func TestLinuxOverlayManager_DrawNoBackend(t *testing.T) {
	tests := []struct {
		name string
		call func(*Manager) error
	}{
		{
			name: "DrawHintsWithStyle",
			call: func(m *Manager) error {
				return m.DrawHintsWithStyle(nil, hints.StyleMode{})
			},
		},
		{
			name: "DrawGrid",
			call: func(m *Manager) error {
				return m.DrawGrid(nil, "", grid.Style{})
			},
		},
		{
			name: "DrawRecursiveGrid",
			call: func(m *Manager) error {
				return m.DrawRecursiveGrid(
					image.Rect(0, 0, 100, 100),
					0, "", domain.GridDimensions{Rows: 2, Cols: 2},
					"", domain.GridDimensions{Rows: 2, Cols: 2},
					recursivegrid.Style{},
					recursivegrid.VirtualPointerState{},
				)
			},
		},
		{
			name: "DrawBisect",
			call: func(m *Manager) error {
				return m.DrawBisect(
					image.Rect(0, 0, 100, 100),
					0, "yubn",
					recursivegrid.Style{},
					recursivegrid.VirtualPointerState{},
				)
			},
		},
		{
			name: "DrawMonitorSelect",
			call: func(m *Manager) error {
				return m.DrawMonitorSelect(nil, manager.MonitorSelectStyle{})
			},
		},
		{
			name: "DrawHintSearchInput",
			call: func(m *Manager) error {
				return m.DrawHintSearchInput(
					"sav", 1,
					hints.NewSearchInputFrame(image.Pt(10, 10), 200),
					hints.SearchInputStyle{},
				)
			},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			err := testCase.call(noBackendManager())
			if err == nil {
				t.Fatalf(
					"%s returned nil with no backend attached; the mode handler would believe "+
						"the overlay was drawn and arm keyboard capture over an invisible mode",
					testCase.name,
				)
			}

			if !derrors.IsNotSupported(err) {
				t.Errorf("%s returned %v (code %q), want CodeNotSupported",
					testCase.name, err, derrors.GetCode(err))
			}
		})
	}
}

func TestLinuxOverlayManager_DrawRealArgs(t *testing.T) {
	mgr := noBackendManager()

	testGrid := domainGrid.NewGrid("abc", image.Rect(0, 0, 800, 600), zap.NewNop())

	err := mgr.DrawGrid(testGrid, "ab", grid.Style{})
	if !derrors.IsNotSupported(err) {
		t.Errorf("DrawGrid with a real grid returned %v, want CodeNotSupported", err)
	}

	drawn := []*hints.Hint{
		hints.NewHint("aa", image.Point{X: 10, Y: 10}, image.Point{X: 20, Y: 10}, ""),
	}

	err = mgr.DrawHintsWithStyle(drawn, hints.StyleMode{})
	if !derrors.IsNotSupported(err) {
		t.Errorf("DrawHintsWithStyle with real hints returned %v, want CodeNotSupported", err)
	}

	targets := []manager.MonitorSelectTarget{{Label: "A", Bounds: image.Rect(0, 0, 800, 600)}}

	err = mgr.DrawMonitorSelect(targets, manager.MonitorSelectStyle{})
	if !derrors.IsNotSupported(err) {
		t.Errorf("DrawMonitorSelect with real targets returned %v, want CodeNotSupported", err)
	}
}

func TestLinuxOverlayManager_SearchNoHints(t *testing.T) {
	tests := map[string]*Manager{
		"x11 attached, handle closed": {backend: linuxOverlayBackendX11, x11: &x11Overlay{}},
		"wlroots attached, handle closed": {
			backend: linuxOverlayBackendWaylandWlroots,
			wlroots: &wlrootsOverlay{},
		},
	}

	for name, mgr := range tests {
		t.Run(name, func(t *testing.T) {
			err := mgr.DrawHintSearchInput(
				"sav", 1,
				hints.NewSearchInputFrame(image.Pt(10, 10), 200),
				hints.SearchInputStyle{},
			)
			if !derrors.IsNotSupported(err) {
				t.Errorf("DrawHintSearchInput returned %v (code %q), want CodeNotSupported",
					err, derrors.GetCode(err))
			}
		})
	}
}

// NewOverlayManager returns a nil *Manager with no display, so Headless must
// work on a nil receiver.
func TestLinuxOverlayManager_Headless(t *testing.T) {
	tests := map[string]*Manager{
		"no backend attached": noBackendManager(),
		"nil manager":         nil,
	}

	for name, mgr := range tests {
		t.Run(name, func(t *testing.T) {
			var overlayManager manager.Interface = mgr

			reporter, ok := overlayManager.(manager.HeadlessReporter)
			if !ok {
				t.Fatal("the Linux manager does not implement HeadlessReporter")
			}

			if !reporter.Headless() {
				t.Error("Headless() = false; there is no surface for an overlay to draw on")
			}

			// A headless manager must build nothing.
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
		})
	}
}

// The mode handler retries draws on screen change, so a later nil would look
// like success.
func TestLinuxOverlayManager_StubsRepeatable(t *testing.T) {
	mgr := noBackendManager()

	for i := range 3 {
		err := mgr.DrawHintsWithStyle(nil, hints.StyleMode{})
		if !derrors.IsNotSupported(err) {
			t.Fatalf("DrawHintsWithStyle call %d returned %v, want CodeNotSupported every time",
				i+1, err)
		}
	}
}

func TestLinuxOverlayManager_HideIndicator(t *testing.T) {
	painted := image.Rect(10, 10, 60, 30)

	tests := map[string]struct {
		indicator ports.Indicator
		paint     func(*Manager)
		stillOn   func(*Manager) bool
	}{
		"mode indicator": {
			indicator: ports.ModeIndicator,
			paint: func(m *Manager) {
				m.modeIndicatorBadgeVisible = true
				m.modeIndicatorBadgeRect = painted
			},
			stillOn: func(m *Manager) bool { return m.modeIndicatorBadgeVisible },
		},
		"sticky modifiers indicator": {
			indicator: ports.StickyModifiersIndicator,
			paint: func(m *Manager) {
				m.stickyBadgeVisible = true
				m.stickyBadgeRect = painted
			},
			stillOn: func(m *Manager) bool { return m.stickyBadgeVisible },
		},
	}

	for name, testCase := range tests {
		t.Run(name, func(t *testing.T) {
			mgr := noBackendManager()
			testCase.paint(mgr)

			mgr.HideIndicator(testCase.indicator)

			if testCase.stillOn(mgr) {
				t.Error("HideIndicator left the badge on screen")
			}
		})
	}
}

// The cursor visibility path hides the pointer with the mode handler's lock
// held (`internal/app/modes/AGENTS.md`).
func TestLinuxOverlayManager_HideLockFree(t *testing.T) {
	mgr := noBackendManager()

	mgr.renderMu.Lock()
	defer mgr.renderMu.Unlock()

	done := make(chan struct{})

	go func() {
		defer close(done)

		mgr.HideIndicator(ports.VirtualPointerIndicator)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("HideIndicator blocked on renderMu while hiding the virtual pointer")
	}
}
