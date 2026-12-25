package overlay_test

import (
	"context"
	"image"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay"
	rendergrid "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/grid"
	renderhints "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/hints"
	renderrecursivegrid "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/recursivegrid"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// blockedDestroyTimeout is how long a test waits for a Destroy that must
// return.
const blockedDestroyTimeout = 2 * time.Second

// countingManager counts backend calls. It also implements the keyboard grab
// and capability report, because the port calls the backend for both.
type countingManager struct {
	headlessManager

	mu    sync.Mutex
	calls int
}

var (
	_ overlay.ManagerInterface   = (*countingManager)(nil)
	_ overlay.CapabilityReporter = (*countingManager)(nil)
)

func (m *countingManager) Show()                             { m.hit() }
func (m *countingManager) Hide()                             { m.hit() }
func (m *countingManager) Clear()                            { m.hit() }
func (m *countingManager) ClearCache()                       { m.hit() }
func (m *countingManager) ResizeToActiveScreen()             { m.hit() }
func (m *countingManager) SetActiveScreen(_ image.Rectangle) { m.hit() }
func (m *countingManager) SwitchTo(_ overlay.Mode)           { m.hit() }
func (m *countingManager) Destroy()                          { m.hit() }

func (m *countingManager) Mode() overlay.Mode                           { m.hit(); return overlay.ModeIdle }
func (m *countingManager) HideHintSearchInput()                         { m.hit() }
func (m *countingManager) DrawModeIndicator(_, _ int)                   { m.hit() }
func (m *countingManager) UpdateGridMatches(_ string)                   { m.hit() }
func (m *countingManager) SetHideUnmatched(_ bool)                      { m.hit() }
func (m *countingManager) HideGridPointer(_ overlay.Mode)               { m.hit() }
func (m *countingManager) Flush()                                       { m.hit() }
func (m *countingManager) SetSharingType(_ bool)                        { m.hit() }
func (m *countingManager) ShowIndicator(_ ports.Indicator)              { m.hit() }
func (m *countingManager) HideIndicator(_ ports.Indicator)              { m.hit() }
func (m *countingManager) DrawVirtualPointer(_, _ int, _ int, _ string) { m.hit() }

func (m *countingManager) ResizeIndicatorToActiveScreen(_ ports.Indicator) { m.hit() }

func (m *countingManager) DrawStickyModifiersIndicator(_, _ int, _ string) { m.hit() }

func (m *countingManager) DrawMouseActionIndicator(
	_ image.Point,
	_ ports.MouseActionIndicatorStyle,
) {
	m.hit()
}

func (m *countingManager) ConfigureComponents(_ *config.Config, _ overlay.PointerAppearance) {
	m.hit()
}

func (m *countingManager) DrawHintsWithStyle(
	_ []*renderhints.Hint,
	_ renderhints.StyleMode,
) error {
	m.hit()

	return nil
}

func (m *countingManager) DrawHintSearchInput(
	_ string,
	_ int,
	_ renderhints.SearchInputFrame,
	_ renderhints.SearchInputStyle,
) error {
	m.hit()

	return nil
}

func (m *countingManager) DrawGrid(_ *domainGrid.Grid, _ string, _ rendergrid.Style) error {
	m.hit()

	return nil
}

func (m *countingManager) DrawRecursiveGrid(
	_ image.Rectangle,
	_ int,
	_ string,
	_ domain.GridDimensions,
	_ string,
	_ domain.GridDimensions,
	_ renderrecursivegrid.Style,
	_ renderrecursivegrid.VirtualPointerState,
) error {
	m.hit()

	return nil
}

func (m *countingManager) DrawBisect(
	_ image.Rectangle,
	_ int,
	_ string,
	_ renderrecursivegrid.Style,
	_ renderrecursivegrid.VirtualPointerState,
) error {
	m.hit()

	return nil
}

func (m *countingManager) ShowSubgrid(
	_ *domainGrid.Cell,
	_ rendergrid.Style,
	_ renderrecursivegrid.VirtualPointerState,
) {
	m.hit()
}

func (m *countingManager) DrawGridPointer(
	_ overlay.Mode,
	_ image.Point,
	_ overlay.PointerAppearance,
) {
	m.hit()
}

func (m *countingManager) OverlayCapabilities() ports.FeatureCapability {
	m.hit()

	return ports.FeatureCapability{
		Status: ports.FeatureStatusSupported,
		Detail: "counting overlay available",
	}
}

func (m *countingManager) hit() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.calls++
}

// reached reports how many times the backend has been called in all.
func (m *countingManager) reached() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.calls
}

// portCall is one ports.OverlayPort call and a name for it.
type portCall struct {
	name string
	call func(ports.OverlayPort)
}

// everyPortCall lists the ports.OverlayPort calls except Destroy. Each one must
// call the backend while the overlay is alive, or the check after Destroy
// proves nothing.
func everyPortCall() []portCall {
	screen := image.Rect(0, 0, 1920, 1080)

	return []portCall{
		{"Health", func(p ports.OverlayPort) { _ = p.Health(context.Background()) }},
		{"ShowFrame", func(p ports.OverlayPort) {
			_ = p.ShowFrame(context.Background(), ports.ScrollFrame{})
		}},
		{"RedrawFrame", func(p ports.OverlayPort) {
			_ = p.RedrawFrame(context.Background(), ports.GridFrame{Grid: destroyedTestGrid()})
		}},
		{"ClearFrame", func(p ports.OverlayPort) { _ = p.ClearFrame(context.Background()) }},
		{"SetActiveScreen", func(p ports.OverlayPort) { p.SetActiveScreen(screen) }},
		{"DrawHintSearch", func(p ports.OverlayPort) {
			_ = p.DrawHintSearch(ports.HintSearch{Screen: screen})
		}},
		{"HideHintSearch", func(p ports.OverlayPort) { p.HideHintSearch() }},
		{"UpdateGridMatches", func(p ports.OverlayPort) { p.UpdateGridMatches("a") }},
		{"SetGridHideUnmatched", func(p ports.OverlayPort) { p.SetGridHideUnmatched(true) }},
		{"ShowGridSubgrid", func(p ports.OverlayPort) {
			p.ShowGridSubgrid(&domainGrid.Cell{}, ports.GridPointer{})
		}},
		{"UpdateGridPointer", func(p ports.OverlayPort) {
			p.UpdateGridPointer(domain.ModeGrid, ports.GridPointer{Visible: true})
		}},
		{"DrawModeIndicator", func(p ports.OverlayPort) { p.DrawModeIndicator(1, 2) }},
		{"DrawStickyModifiersIndicator", func(p ports.OverlayPort) {
			p.DrawStickyModifiersIndicator(1, 2, "⌘")
		}},
		{"DrawVirtualPointer", func(p ports.OverlayPort) { p.DrawVirtualPointer(1, 2) }},
		{"DrawMouseActionIndicator", func(p ports.OverlayPort) {
			p.DrawMouseActionIndicator(image.Pt(1, 2), ports.MouseActionIndicatorStyle{})
		}},
		{"ShowIndicator", func(p ports.OverlayPort) { p.ShowIndicator(ports.ModeIndicator) }},
		{"HideIndicator", func(p ports.OverlayPort) { p.HideIndicator(ports.ModeIndicator) }},
		{"ResizeIndicatorToActiveScreen", func(p ports.OverlayPort) {
			p.ResizeIndicatorToActiveScreen(ports.ModeIndicator)
		}},
		{"Flush", func(p ports.OverlayPort) { p.Flush() }},
		{"IsVisible", func(p ports.OverlayPort) { _ = p.IsVisible() }},
		{"Refresh", func(p ports.OverlayPort) { _ = p.Refresh(context.Background()) }},
		{"ApplyConfig", func(p ports.OverlayPort) { p.ApplyConfig(config.DefaultConfig()) }},
		{"RefreshStyles", func(p ports.OverlayPort) { p.RefreshStyles() }},
		{"SetHiddenInScreenShare", func(p ports.OverlayPort) { p.SetHiddenInScreenShare(true) }},
	}
}

// destroyedPort builds the adapter over manager with a real resolver, so a
// reload sends the backend two notifications like in the daemon.
func destroyedPort(manager overlay.ManagerInterface) ports.OverlayPort {
	return overlay.NewAdapter(
		manager,
		overlay.NewStyleResolver(manager, config.DefaultConfig(), nil, zap.NewNop()),
		zap.NewNop(),
	)
}

func TestAdapterDestroy_BlocksPortCalls(t *testing.T) {
	t.Parallel()

	for _, testCase := range everyPortCall() {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			manager := &countingManager{}
			port := destroyedPort(manager)

			testCase.call(port)

			alive := manager.reached()
			if alive == 0 {
				t.Fatalf("%s never reached the backend while the overlay was alive", testCase.name)
			}

			port.Destroy()

			afterDestroy := manager.reached()

			testCase.call(port)

			if got := manager.reached(); got != afterDestroy {
				t.Errorf(
					"%s reached the backend %d more times after Destroy, want 0",
					testCase.name, got-afterDestroy,
				)
			}
		})
	}
}

func TestAdapterDestroy_RacedCaller(t *testing.T) {
	t.Parallel()

	manager := &countingManager{}
	port := destroyedPort(manager)

	port.Destroy()

	showErr := port.ShowFrame(context.Background(), ports.ScrollFrame{})
	if showErr != nil {
		t.Errorf("ShowFrame() after Destroy = %v, want nil", showErr)
	}

	redrawErr := port.RedrawFrame(
		context.Background(),
		ports.GridFrame{Grid: destroyedTestGrid()},
	)
	if redrawErr != nil {
		t.Errorf("RedrawFrame() after Destroy = %v, want nil", redrawErr)
	}

	clearErr := port.ClearFrame(context.Background())
	if clearErr != nil {
		t.Errorf("ClearFrame() after Destroy = %v, want nil", clearErr)
	}

	searchErr := port.DrawHintSearch(ports.HintSearch{})
	if searchErr != nil {
		t.Errorf("DrawHintSearch() after Destroy = %v, want nil", searchErr)
	}

	refreshErr := port.Refresh(context.Background())
	if refreshErr != nil {
		t.Errorf("Refresh() after Destroy = %v, want nil", refreshErr)
	}

	healthErr := port.Health(context.Background())
	if !derrors.IsNotSupported(healthErr) {
		t.Errorf("Health() after Destroy = %v, want a CodeNotSupported error", healthErr)
	}

	if port.IsVisible() {
		t.Error("IsVisible() after Destroy = true, want false: nothing is on screen")
	}
}

func TestAdapterDestroy_Twice(t *testing.T) {
	t.Parallel()

	manager := &countingManager{}
	port := destroyedPort(manager)

	before := manager.reached()

	port.Destroy()

	released := manager.reached()
	if released != before+1 {
		t.Fatalf("Destroy() made %d backend calls, want exactly the one release", released-before)
	}

	done := make(chan struct{})

	go func() {
		defer close(done)

		port.Destroy()
	}()

	select {
	case <-done:
	case <-time.After(blockedDestroyTimeout):
		t.Fatal("a second Destroy did not return")
	}

	if got := manager.reached(); got != released {
		t.Errorf("a second Destroy released the backend again (%d calls, want %d)", got, released)
	}
}

// destroyedTestGrid is the smallest grid a redraw can carry.
func destroyedTestGrid() *domainGrid.Grid {
	return domainGrid.NewGridWithLabels("abcd", "", "", image.Rect(0, 0, 400, 300), zap.NewNop())
}
