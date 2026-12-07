package modes

import (
	"image"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/geometry"
	"github.com/y3owk1n/neru/internal/ports"
)

// CurrentSelectionPoint returns the active mode's selection point, if any.
func (h *Handler) CurrentSelectionPoint() (image.Point, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()

	tracker, ok := activeModeExtension[selectionTracker](&h.handlerState)
	if !ok {
		return image.Point{}, false
	}

	return tracker.SelectionPoint()
}

// ClearCurrentSelectionPoint clears the active mode's selection point. False
// when the mode tracks no selection.
func (h *Handler) ClearCurrentSelectionPoint() bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	tracker, ok := activeModeExtension[selectionTracker](&h.handlerState)
	if !ok {
		return false
	}

	return tracker.ClearSelectionPoint()
}

// cursorFollowContext is the cursor follow selection preference shared by the
// hints, grid and recursive grid contexts.
type cursorFollowContext interface {
	CursorFollowSelection() bool
	SetCursorFollowSelection(cursorFollowSelection bool)
	ToggleCursorFollowSelection() bool
}

// applyCursorFollow sets the preference to desired, or toggles it when nil,
// and returns the new value. The mode handles any follow-up.
func applyCursorFollow(modeContext cursorFollowContext, desired *bool) bool {
	if desired == nil {
		return modeContext.ToggleCursorFollowSelection()
	}

	modeContext.SetCursorFollowSelection(*desired)

	return *desired
}

// CursorFollowSelection reports whether the real cursor follows the active
// mode's selection. The second result is false when no mode with the
// preference is active.
func (h *Handler) CursorFollowSelection() (bool, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()

	follower, ok := activeModeExtension[cursorFollowSelector](&h.handlerState)
	if !ok {
		return false, false
	}

	return follower.CursorFollowSelection()
}

// ToggleCursorFollowSelection toggles cursor-follow-selection for the active mode.
func (h *Handler) ToggleCursorFollowSelection() (bool, bool) {
	return h.applyCursorFollowSelection(nil)
}

// SetCursorFollowSelection turns cursor follow selection on or off for the
// active mode.
func (h *Handler) SetCursorFollowSelection(enabled bool) (bool, bool) {
	return h.applyCursorFollowSelection(&enabled)
}

// applyCursorFollowSelection sets the preference to desired, or toggles it when
// nil, and returns the new value. Setting the current value still runs the
// follow-up, so "on" always ends with the cursor on the selection.
func (h *Handler) applyCursorFollowSelection(desired *bool) (bool, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()

	follower, ok := activeModeExtension[cursorFollowSelector](&h.handlerState)
	if !ok {
		return false, false
	}

	return follower.ApplyCursorFollowSelection(desired)
}

// moveCursorToSelection moves the real cursor to the stored selection point
// when enabled.
func (h *handlerState) moveCursorToSelection(
	enabled bool,
	selectionPoint func() (image.Point, bool),
) {
	if !enabled || h.actionService == nil {
		return
	}

	target, ok := selectionPoint()
	if !ok {
		return
	}

	moveCursorErr := h.actionService.MoveCursorToPoint(h.ctx, target)
	if moveCursorErr != nil {
		h.logger.Error("Failed to move cursor", zap.Error(moveCursorErr))
	}
}

// refreshGridVirtualPointer shows the virtual pointer at grid mode's
// selection, or hides it when the cursor follows the selection. For keys that
// move only the pointer. Opening a subgrid passes the pointer itself (#1492).
func (h *handlerState) refreshGridVirtualPointer() {
	if h.grid == nil || h.grid.Context == nil {
		return
	}

	h.updateGridPointer(domain.ModeGrid, h.gridPointer())
}

// gridPointer is the pointer grid mode should show. The subgrid open reads it
// too.
func (h *handlerState) gridPointer() ports.GridPointer {
	if h.grid == nil || h.grid.Context == nil {
		return ports.GridPointer{}
	}

	return selectionPointer(
		h.grid.Context.SelectionPoint,
		h.grid.Context.CursorFollowSelection(),
		h.screenBounds,
	)
}

// refreshRecursiveGridVirtualPointer does the same for recursive-grid mode.
func (h *handlerState) refreshRecursiveGridVirtualPointer() {
	h.updateGridPointer(domain.ModeRecursiveGrid, h.recursiveGridPointer())
}

// recursiveGridPointer is the pointer recursive-grid mode should show. The
// frame reads it too, since the backend paints the pointer with the cells.
func (h *handlerState) recursiveGridPointer() ports.GridPointer {
	if h.recursiveGrid == nil || h.recursiveGrid.Context == nil {
		return ports.GridPointer{}
	}

	return selectionPointer(
		h.recursiveGrid.Context.SelectionPoint,
		h.recursiveGrid.Context.CursorFollowSelection(),
		h.screenBounds,
	)
}

// refreshBisectVirtualPointer does the same for bisect mode.
func (h *handlerState) refreshBisectVirtualPointer() {
	h.updateGridPointer(domain.ModeBisect, h.bisectPointer())
}

// bisectPointer is the pointer bisect mode should show. Each cut's frame
// includes it.
func (h *handlerState) bisectPointer() ports.GridPointer {
	if h.bisect == nil || h.bisect.Context == nil {
		return ports.GridPointer{}
	}

	return selectionPointer(
		h.bisect.Context.SelectionPoint,
		h.bisect.Context.CursorFollowSelection(),
		h.screenBounds,
	)
}

// selectionPointer returns the pointer to draw, in screen local coordinates.
// Visible only with a selection the real cursor isn't following.
func selectionPointer(
	selection func() (image.Point, bool),
	cursorFollowsSelection bool,
	screenBounds image.Rectangle,
) ports.GridPointer {
	point, ok := selection()
	if !ok || cursorFollowsSelection {
		return ports.GridPointer{}
	}

	return ports.GridPointer{
		Visible:  true,
		Position: geometry.ConvertToLocalCoordinates(point, screenBounds),
	}
}
