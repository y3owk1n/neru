package modes

import (
	"context"
	"image"

	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/modecmd"
	"github.com/y3owk1n/neru/internal/ports"
)

// Mode, then the optional extensions grid implements (extensions.go).
var (
	_ Mode                    = (*GridMode)(nil)
	_ selectionTracker        = (*GridMode)(nil)
	_ cellNavigator           = (*GridMode)(nil)
	_ cursorFollowSelector    = (*GridMode)(nil)
	_ exitStepReporter        = (*GridMode)(nil)
	_ inputEditor             = (*GridMode)(nil)
	_ hotkeyOverrideReporter  = (*GridMode)(nil)
	_ themeRefresher          = (*GridMode)(nil)
	_ screenRefresher         = (*GridMode)(nil)
	_ captureScopeReporter    = (*GridMode)(nil)
	_ selectionRegionReporter = (*GridMode)(nil)
)

// GridMode implements the Mode interface for grid navigation.
type GridMode struct {
	baseMode
}

// NewGridMode creates a new grid mode implementation.
func NewGridMode(handler *handlerState) *GridMode {
	return &GridMode{
		baseMode: newBaseMode(handler, "GridMode"),
	}
}

// Activate enters grid mode with the activation's flags.
func (m *GridMode) Activate(activation modecmd.Activation) {
	m.handler.activateGridModeWithAction(activation)
}

// HandleKey processes a key press within grid mode.
func (m *GridMode) HandleKey(key string) {
	m.handler.handleGridModeKey(key)
}

// RefreshForMonitorMove rebuilds the grid for the new display, dropping input
// and selection.
func (m *GridMode) RefreshForMonitorMove(_ context.Context, targetBounds image.Rectangle) {
	m.handler.refreshGridForMonitorMove(targetBounds)
}

// RefreshForThemeChange redraws the current grid and input in the new
// colors. Nothing is rebuilt.
func (m *GridMode) RefreshForThemeChange() bool {
	handler := m.handler

	if handler.grid == nil || handler.grid.Context == nil {
		return false
	}

	gridInstancePtr := handler.grid.Context.GridInstance()
	if gridInstancePtr == nil || *gridInstancePtr == nil {
		return false
	}

	currentInput := ""
	if handler.grid.Manager != nil {
		currentInput = handler.grid.Manager.CurrentInput()
	}

	handler.redrawFrame(
		ports.GridFrame{Grid: *gridInstancePtr, Input: currentInput},
		"refresh grid after theme change",
	)

	handler.refreshGridVirtualPointer()

	return true
}

// RefreshForScreenChange rebuilds the grid for the changed display, dropping
// input and selection. Returns false only when grid is disabled, so the
// caller resizes the overlay.
func (m *GridMode) RefreshForScreenChange(_ context.Context) bool {
	handler := m.handler

	if handler.config == nil || !handler.config.Grid.Enabled {
		return false
	}

	if handler.refreshGridForScreenChange() {
		handler.logger.Debug("Grid overlay resized and regenerated for new screen bounds")
	} else {
		handler.logger.Debug("Grid screen-change refresh was not drawn")
	}

	return true
}

// Exit tears grid mode down.
func (m *GridMode) Exit() {
	m.handler.cleanupGridMode()
}

// SelectionWrites reports how many times this session has set its selection.
func (m *GridMode) SelectionWrites() uint64 {
	if m.handler.grid == nil || m.handler.grid.Context == nil {
		return 0
	}

	return m.handler.grid.Context.SelectionWrites()
}

// SelectionRegion reports the selected cell, the one an open subgrid divides
// or a full label picked with --no-subgrid. False before a pick.
func (m *GridMode) SelectionRegion() (image.Rectangle, bool) {
	if m.handler.grid == nil || m.handler.grid.Manager == nil {
		return image.Rectangle{}, false
	}

	cell, picked := m.handler.grid.Manager.SelectedCell()
	if !picked {
		return image.Rectangle{}, false
	}

	return cell.Bounds().Add(m.handler.screenBounds.Min), true
}

// SelectionPoint reports the cell grid mode currently has selected.
func (m *GridMode) SelectionPoint() (image.Point, bool) {
	if m.handler.grid == nil || m.handler.grid.Context == nil {
		return image.Point{}, false
	}

	return m.handler.grid.Context.SelectionPoint()
}

// ClearSelectionPoint forgets the selected cell and hides the virtual
// pointer.
func (m *GridMode) ClearSelectionPoint() bool {
	if m.handler.grid == nil || m.handler.grid.Context == nil {
		return false
	}

	m.handler.grid.Context.ClearSelectionPoint()
	m.handler.refreshGridVirtualPointer()

	return true
}

// PlaceSelectionPoint moves the selection onto point and the virtual pointer
// with it.
func (m *GridMode) PlaceSelectionPoint(point image.Point) {
	if m.handler.grid == nil || m.handler.grid.Context == nil {
		return
	}

	m.handler.grid.Context.SetSelectionPoint(point)
	m.handler.refreshGridVirtualPointer()
}

// SelectionAnchor returns the selected cell when the real cursor isn't
// following the selection.
func (m *GridMode) SelectionAnchor() (image.Point, bool) {
	if m.handler.grid == nil || m.handler.grid.Context == nil ||
		m.handler.grid.Context.CursorFollowSelection() {
		return image.Point{}, false
	}

	return m.handler.grid.Context.SelectionPoint()
}

// MoveCell moves an open subgrid to a neighboring cell. The subgrid callback
// does the rest.
func (m *GridMode) MoveCell(dir domain.Direction, count int) {
	if m.handler.grid == nil || m.handler.grid.Manager == nil {
		return
	}

	m.handler.grid.Manager.MoveDirection(dir, count)
}

// CursorFollowSelection reports whether the real cursor follows the selected
// cell.
func (m *GridMode) CursorFollowSelection() (bool, bool) {
	modeContext, ok := m.cursorFollowContext()
	if !ok {
		return false, false
	}

	return modeContext.CursorFollowSelection(), true
}

// ApplyCursorFollowSelection sets or toggles the preference. The virtual
// pointer shows only while the cursor stays put, and turning following on
// moves the cursor to the selected cell.
func (m *GridMode) ApplyCursorFollowSelection(desired *bool) (bool, bool) {
	modeContext, ok := m.cursorFollowContext()
	if !ok {
		return false, false
	}

	enabled := applyCursorFollow(modeContext, desired)

	m.handler.refreshGridVirtualPointer()
	m.handler.moveCursorToSelection(enabled, m.handler.grid.Context.SelectionPoint)

	return enabled, true
}

// ExitSteps reports the --on-exit steps this grid session was activated with.
func (m *GridMode) ExitSteps() []string {
	if m.handler.grid == nil || m.handler.grid.Context == nil {
		return nil
	}

	return m.handler.grid.Context.OnExit()
}

// ResetInput clears the typed label and selection and redraws the full grid.
func (m *GridMode) ResetInput() {
	handler := m.handler

	if handler.grid == nil || handler.grid.Manager == nil {
		return
	}

	handler.grid.Manager.Reset()

	// Context and Manager are built together, so the nil check above holds for
	// both.
	handler.grid.Context.ClearSelectionPoint()

	gridInstancePtr := handler.grid.Context.GridInstance()
	if gridInstancePtr == nil || *gridInstancePtr == nil {
		return
	}

	handler.redrawFrame(
		ports.GridFrame{
			Grid:  *gridInstancePtr,
			Input: handler.grid.Manager.CurrentInput(),
		},
		"redraw grid after reset",
	)

	handler.refreshGridVirtualPointer()
}

// Backspace removes the last typed label character. The update callback
// redraws.
func (m *GridMode) Backspace() {
	if m.handler.grid == nil || m.handler.grid.Manager == nil {
		return
	}

	m.handler.grid.Manager.HandleBackspace()
}

// HasAppHotkeyOverrides reports whether [grid.apps] binds any per-app hotkey.
func (m *GridMode) HasAppHotkeyOverrides() bool {
	if m.handler.config == nil {
		return false
	}

	return m.handler.config.Grid.HasAppHotkeyOverrides()
}

// ActiveCaptureScope reports the scope the open grid session started from.
func (m *GridMode) ActiveCaptureScope() string {
	if m.handler.grid == nil || m.handler.grid.Context == nil {
		return ""
	}

	return m.handler.grid.Context.CaptureScope()
}

// cursorFollowContext returns the grid session context, or false with no
// session.
func (m *GridMode) cursorFollowContext() (cursorFollowContext, bool) {
	if m.handler.grid == nil || m.handler.grid.Context == nil {
		return nil, false
	}

	return m.handler.grid.Context, true
}
