package modes

import (
	"context"
	"image"

	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/ports"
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
	selectionMethods
}

// NewGridMode creates a new grid mode implementation.
func NewGridMode(handler *handlerState) *GridMode {
	return &GridMode{
		baseMode:       newBaseMode(handler, "GridMode"),
		owner:          handler,
		session:        handler.gridSession,
		refreshPointer: handler.refreshGridVirtualPointer,
		afterFollow:    handler.refreshGridVirtualPointer,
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

// MoveCell moves an open subgrid to a neighboring cell. The subgrid callback
// does the rest.
func (m *GridMode) MoveCell(dir domain.Direction, count int) {
	if m.handler.grid == nil || m.handler.grid.Manager == nil {
		return
	}

	m.handler.grid.Manager.MoveDirection(dir, count)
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
