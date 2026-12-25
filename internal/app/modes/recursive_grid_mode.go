package modes

import (
	"context"
	"image"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/geometry"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
)

// Mode, then the optional extensions recursive-grid mode implements (extensions.go).
var (
	_ Mode                    = (*RecursiveGridMode)(nil)
	_ selectionTracker        = (*RecursiveGridMode)(nil)
	_ cellNavigator           = (*RecursiveGridMode)(nil)
	_ cursorFollowSelector    = (*RecursiveGridMode)(nil)
	_ exitStepReporter        = (*RecursiveGridMode)(nil)
	_ inputEditor             = (*RecursiveGridMode)(nil)
	_ hotkeyOverrideReporter  = (*RecursiveGridMode)(nil)
	_ themeRefresher          = (*RecursiveGridMode)(nil)
	_ screenRefresher         = (*RecursiveGridMode)(nil)
	_ captureScopeReporter    = (*RecursiveGridMode)(nil)
	_ selectionRegionReporter = (*RecursiveGridMode)(nil)
)

// RecursiveGridMode implements the Mode interface for recursive-grid navigation.
type RecursiveGridMode struct {
	baseMode
	selectionMethods
}

// NewRecursiveGridMode creates a new recursive-grid mode instance.
func NewRecursiveGridMode(handler *handlerState) *RecursiveGridMode {
	return &RecursiveGridMode{
		baseMode:       newBaseMode(handler, "RecursiveGridMode"),
		owner:          handler,
		session:        handler.recursiveGridSession,
		refreshPointer: handler.refreshRecursiveGridVirtualPointer,
		afterFollow:    handler.refreshRecursiveGridVirtualPointer,
	}
}

// Activate enters recursive-grid mode with the activation's flags.
func (m *RecursiveGridMode) Activate(activation modecmd.Activation) {
	m.handler.activateRecursiveGridModeWithAction(activation)
}

// HandleKey processes a key press within recursive-grid mode.
func (m *RecursiveGridMode) HandleKey(key string) {
	m.handler.handleRecursiveGridKey(key)
}

// RefreshForMonitorMove remaps the zoom history onto the display the cursor
// landed on, so the narrowed region survives the move.
func (m *RecursiveGridMode) RefreshForMonitorMove(
	_ context.Context,
	targetBounds image.Rectangle,
) {
	m.handler.refreshRecursiveGridForMonitorMove(targetBounds)
}

// RefreshForThemeChange redraws the zoomed region in the new colors, keeping
// the zoom history. Returns false with no manager, since nothing was drawn.
func (m *RecursiveGridMode) RefreshForThemeChange() bool {
	handler := m.handler

	if handler.recursiveGrid == nil || handler.recursiveGrid.Manager == nil {
		return false
	}

	handler.updateRecursiveGridOverlay()
	handler.refreshRecursiveGridVirtualPointer()

	return true
}

// RefreshForScreenChange remaps the zoom history onto the new display layout,
// so the narrowed region survives. Returns false when recursive grid is
// disabled or has no component, and the caller resizes the overlay.
func (m *RecursiveGridMode) RefreshForScreenChange(_ context.Context) bool {
	handler := m.handler

	if handler.config == nil || !handler.config.RecursiveGrid.Enabled ||
		handler.recursiveGrid == nil {
		return false
	}

	handler.refreshRecursiveGridForScreenChange()

	handler.logger.Debug("Recursive-grid overlay resized and regenerated for new screen bounds")

	return true
}

// Exit tears recursive-grid mode down.
func (m *RecursiveGridMode) Exit() {
	m.handler.cleanupRecursiveGridMode()
}

// SelectionRegion reports the region the zoom has reached, or the final cell
// once the grid can't divide. False at the top level with no cell picked.
func (m *RecursiveGridMode) SelectionRegion() (image.Rectangle, bool) {
	if m.handler.recursiveGrid == nil || m.handler.recursiveGrid.Manager == nil {
		return image.Rectangle{}, false
	}

	grid := m.handler.recursiveGrid.Manager.CurrentGrid()
	if grid.CurrentDepth() == 0 && !grid.HasFinalCell() {
		return image.Rectangle{}, false
	}

	return grid.EffectiveBounds().Add(m.handler.screenBounds.Min), true
}

// MoveCell moves the highlighted region at the current depth, crossing into a
// neighboring parent at an edge. The manager refuses moves off screen.
func (m *RecursiveGridMode) MoveCell(dir domain.Direction, count int) {
	handler := m.handler

	if handler.recursiveGrid == nil || handler.recursiveGrid.Manager == nil {
		return
	}

	center, moved := handler.recursiveGrid.Manager.MoveDirection(dir, count)
	if !moved {
		return
	}

	// The update callback already set the selection and redrew.
	absoluteCenter := geometry.ConvertToAbsoluteCoordinates(center, handler.screenBounds)

	if handler.recursiveGrid.Context != nil &&
		!handler.recursiveGrid.Context.CursorFollowSelection() {
		handler.refreshRecursiveGridVirtualPointer()

		return
	}

	err := handler.actionService.MoveCursorToPoint(handler.ctx, absoluteCenter)
	if err != nil {
		handler.logger.Error(
			"Failed to move cursor after recursive-grid cell move",
			zap.Error(err),
		)
	}
}

// ExitSteps reports the --on-exit steps this recursive-grid session was
// activated with.
func (m *RecursiveGridMode) ExitSteps() []string {
	if m.handler.recursiveGrid == nil || m.handler.recursiveGrid.Context == nil {
		return nil
	}

	return m.handler.recursiveGrid.Context.OnExit()
}

// ResetInput zooms back out to the full screen and drops the zoom history.
func (m *RecursiveGridMode) ResetInput() {
	if m.handler.recursiveGrid == nil || m.handler.recursiveGrid.Manager == nil {
		return
	}

	m.handler.recursiveGrid.Manager.Reset()

	m.settleAtCurrentCenter("Failed to move cursor after recursive-grid reset")
}

// Backspace zooms out one level. At the top it does nothing.
func (m *RecursiveGridMode) Backspace() {
	if m.handler.recursiveGrid == nil || m.handler.recursiveGrid.Manager == nil ||
		!m.handler.recursiveGrid.Manager.Backtrack() {
		return
	}

	m.settleAtCurrentCenter("Failed to move cursor after recursive-grid backspace")
}

// HasAppHotkeyOverrides reports whether [recursive_grid.apps] binds any per-app
// hotkey.
func (m *RecursiveGridMode) HasAppHotkeyOverrides() bool {
	if m.handler.config == nil {
		return false
	}

	return m.handler.config.RecursiveGrid.HasAppHotkeyOverrides()
}

// settleAtCurrentCenter selects the current region's center, redraws, and
// moves the virtual pointer there, or the real cursor when it follows.
func (m *RecursiveGridMode) settleAtCurrentCenter(moveFailureMessage string) {
	handler := m.handler

	center := handler.recursiveGrid.Manager.CurrentCenter()

	absoluteCenter := geometry.ConvertToAbsoluteCoordinates(center, handler.screenBounds)
	if handler.recursiveGrid.Context != nil {
		handler.recursiveGrid.Context.SetSelectionPoint(absoluteCenter)
	}

	handler.updateRecursiveGridOverlay()

	if handler.recursiveGrid.Context != nil &&
		!handler.recursiveGrid.Context.CursorFollowSelection() {
		handler.refreshRecursiveGridVirtualPointer()

		return
	}

	err := handler.actionService.MoveCursorToPoint(handler.ctx, absoluteCenter)
	if err != nil {
		handler.logger.Error(moveFailureMessage, zap.Error(err))
	}
}
