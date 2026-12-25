package overlay_test

import (
	"image"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay"
	overlaymanager "github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
	rendergrid "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/grid"
	renderhints "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/hints"
	renderrecursivegrid "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/recursivegrid"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// headlessManager implements the backend contract without a display. Most
// methods are no-ops. The fakes below embed it and succeed at anything they
// don't override.
type headlessManager struct{}

var (
	_ overlay.ManagerInterface = (*headlessManager)(nil)
	_ overlay.HeadlessReporter = (*headlessManager)(nil)
)

func (n *headlessManager) WaylandKeyboardChannel() <-chan overlaymanager.TypedKey { return nil }

func (n *headlessManager) Show() {}

func (n *headlessManager) Hide() {}

func (n *headlessManager) Clear() {}

func (n *headlessManager) ClearCache() {}

func (n *headlessManager) ResizeToActiveScreen() {}

func (n *headlessManager) SetActiveScreen(screen image.Rectangle) {}

func (n *headlessManager) SwitchTo(next overlay.Mode) {}

func (n *headlessManager) Subscribe(fn func(overlay.StateChange)) uint64 { return 0 }

func (n *headlessManager) Unsubscribe(id uint64) {}

func (n *headlessManager) Destroy() {}

func (n *headlessManager) Mode() overlay.Mode { return overlay.ModeIdle }

// Headless reports that the no-op manager has no surface to render on.
func (n *headlessManager) Headless() bool { return true }

// BuildComponents builds nothing, since there's no surface to build against.
func (n *headlessManager) BuildComponents(
	cfg *config.Config,
	theme config.ThemeProvider,
) (overlaymanager.Components, error) {
	return overlaymanager.Components{}, nil
}

func (n *headlessManager) ConfigureComponents(
	cfg *config.Config,
	pointer overlay.PointerAppearance,
) {
}

func (n *headlessManager) DrawHintsWithStyle(
	hs []*renderhints.Hint,
	style renderhints.StyleMode,
) error {
	return nil
}

func (n *headlessManager) DrawHintSearchInput(
	query string,
	resultCount int,
	frame renderhints.SearchInputFrame,
	style renderhints.SearchInputStyle,
) error {
	return nil
}

func (n *headlessManager) HideHintSearchInput() {}

func (n *headlessManager) DrawModeIndicator(x, y int) {}

func (n *headlessManager) DrawStickyModifiersIndicator(x, y int, symbols string) {}

func (n *headlessManager) DrawVirtualPointer(_, _ int, _ int, _ string) {}

func (n *headlessManager) ShowIndicator(indicator ports.Indicator) {}

func (n *headlessManager) HideIndicator(indicator ports.Indicator) {}

func (n *headlessManager) ResizeIndicatorToActiveScreen(indicator ports.Indicator) {}

func (n *headlessManager) DrawMouseActionIndicator(
	point image.Point,
	style ports.MouseActionIndicatorStyle,
) {
}

func (n *headlessManager) DrawGrid(
	g *domainGrid.Grid,
	input string,
	style rendergrid.Style,
) error {
	return nil
}

func (n *headlessManager) DrawRecursiveGrid(
	bounds image.Rectangle,
	depth int,
	keys string,
	dims domain.GridDimensions,
	nextKeys string,
	nextDims domain.GridDimensions,
	style renderrecursivegrid.Style,
	virtualPointer renderrecursivegrid.VirtualPointerState,
) error {
	return nil
}

func (n *headlessManager) DrawBisect(
	bounds image.Rectangle,
	depth int,
	keys string,
	style renderrecursivegrid.Style,
	virtualPointer renderrecursivegrid.VirtualPointerState,
) error {
	return nil
}

func (n *headlessManager) UpdateGridMatches(prefix string) {}

func (n *headlessManager) ShowSubgrid(
	cell *domainGrid.Cell,
	style rendergrid.Style,
	virtualPointer renderrecursivegrid.VirtualPointerState,
) {
}

func (n *headlessManager) SetHideUnmatched(hide bool) {}

func (n *headlessManager) DrawGridPointer(
	_ overlay.Mode,
	_ image.Point,
	_ overlay.PointerAppearance,
) {
}

func (n *headlessManager) HideGridPointer(_ overlay.Mode) {}

func (n *headlessManager) SetSharingType(hide bool) {}

func (n *headlessManager) Flush() {}

// OverlayCapabilities reports that headlessManager does not render overlays.
func (n *headlessManager) OverlayCapabilities() ports.FeatureCapability {
	return ports.FeatureCapability{
		Status: ports.FeatureStatusHeadless,
		Detail: "headless no-op overlay manager",
	}
}
