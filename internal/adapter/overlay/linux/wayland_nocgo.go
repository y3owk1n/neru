//go:build linux && !cgo

package linux

import (
	"image"
	"sync"
	"unsafe"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
	gridcomponent "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/grid"
	hintscomponent "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/hints"
	recursivegridcomponent "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/recursivegrid"
	"github.com/y3owk1n/neru/v2/internal/domain"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// wlrootsOverlay is the no-cgo stand-in. See x11_nocgo.go.
type wlrootsOverlay struct {
	sublayerKeys string
}

func newWlrootsOverlay(logger *zap.Logger) *wlrootsOverlay {
	_ = logger

	return nil
}

func (o *wlrootsOverlay) Healthy() bool { return false }
func (o *wlrootsOverlay) WindowPtr() unsafe.Pointer {
	return nil
}
func (o *wlrootsOverlay) Show()                                                  {}
func (o *wlrootsOverlay) Hide()                                                  {}
func (o *wlrootsOverlay) Clear()                                                 {}
func (o *wlrootsOverlay) Resize()                                                {}
func (o *wlrootsOverlay) Destroy()                                               {}
func (o *wlrootsOverlay) UpdateGridMatches(string)                               {}
func (o *wlrootsOverlay) SetHideUnmatched(bool)                                  {}
func (o *wlrootsOverlay) setActiveScreen(image.Rectangle)                        {}
func (o *wlrootsOverlay) DrawGrid(*domainGrid.Grid, string, gridcomponent.Style) {}
func (o *wlrootsOverlay) forgetGridPointer()                                     {}

func (o *wlrootsOverlay) ShowSubgrid(
	*domainGrid.Cell,
	gridcomponent.Style,
	recursivegridcomponent.VirtualPointerState,
) {
}

func (o *wlrootsOverlay) SetGridPointer(recursivegridcomponent.VirtualPointerState) {}

func (o *wlrootsOverlay) DrawHints(
	[]*hintscomponent.Hint,
	hintscomponent.StyleMode,
	badge.HintOffset,
) {
}

func (o *wlrootsOverlay) DrawRecursiveGridWithSubKeyPreview(
	image.Rectangle,
	int,
	string,
	domain.GridDimensions,
	string,
	domain.GridDimensions,
	recursivegridcomponent.Style,
	recursivegridcomponent.VirtualPointerState,
	bool,
	int,
) {
}
func (o *wlrootsOverlay) Flush() {}

func (o *wlrootsOverlay) DrawBadge(
	int,
	int,
	int,
	string,
	overlayColors,
	overlayBadgeStyle,
) badgeOutcome {
	return badgeNotShown
}

func (o *wlrootsOverlay) HideBadge(int) {}

func (o *wlrootsOverlay) DrawHintSearchInput(
	string,
	hintscomponent.SearchInputFrame,
	hintscomponent.SearchInputStyle,
) image.Rectangle {
	return image.Rectangle{}
}

func (o *wlrootsOverlay) HideHintSearchInput(image.Rectangle) {}

func (o *wlrootsOverlay) DrawMonitorSelect(
	[]manager.MonitorSelectTarget,
	manager.MonitorSelectStyle,
) {
}

func (o *wlrootsOverlay) DrawMouseActionIndicator(image.Point, ports.MouseActionIndicatorStyle) {}

func (o *wlrootsOverlay) cancelAnimation()               {}
func (o *wlrootsOverlay) setRenderMu(_ *sync.Mutex)      {}
func (o *wlrootsOverlay) setKeyboardCaptureEnabled(bool) {}
func (o *wlrootsOverlay) startPoller()                   {}

// withBlanked just runs capture. This build draws no overlay.
func (o *wlrootsOverlay) withBlanked(_ image.Rectangle, capture func() error) error {
	return capture()
}

func (o *wlrootsOverlay) showsNothing() bool { return true }

func (o *wlrootsOverlay) drawnOn() []image.Rectangle { return nil }

func (o *wlrootsOverlay) DrawVim(manager.VimScene, manager.VimStyle) {}
