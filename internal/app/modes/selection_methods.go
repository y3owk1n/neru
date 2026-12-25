package modes

import (
	"image"

	"github.com/y3owk1n/neru/v2/internal/app/components/session"
)

// selectionMethods holds the selection, cursor follow and capture scope
// extensions that grid, recursive grid and bisect share. Each mode embeds one.
type selectionMethods struct {
	owner *handlerState
	// session returns the open session, or nil when none is open.
	session func() *session.Selection
	// refreshPointer redraws the virtual pointer after the selection moved.
	refreshPointer func()
	// afterFollow redraws after the cursor follow preference changed.
	afterFollow func()
}

// SelectionWrites reports how many times this session has set its selection.
func (s selectionMethods) SelectionWrites() uint64 {
	sel := s.session()
	if sel == nil {
		return 0
	}

	return sel.SelectionWrites()
}

// SelectionPoint reports the point the mode currently has selected.
func (s selectionMethods) SelectionPoint() (image.Point, bool) {
	sel := s.session()
	if sel == nil {
		return image.Point{}, false
	}

	return sel.SelectionPoint()
}

// ClearSelectionPoint forgets the selection and hides the virtual pointer.
func (s selectionMethods) ClearSelectionPoint() bool {
	sel := s.session()
	if sel == nil {
		return false
	}

	sel.ClearSelectionPoint()
	s.refreshPointer()

	return true
}

// PlaceSelectionPoint moves the selection onto point and the virtual pointer
// with it.
func (s selectionMethods) PlaceSelectionPoint(point image.Point) {
	sel := s.session()
	if sel == nil {
		return
	}

	sel.SetSelectionPoint(point)
	s.refreshPointer()
}

// SelectionAnchor returns the selection when the real cursor isn't following
// it.
func (s selectionMethods) SelectionAnchor() (image.Point, bool) {
	sel := s.session()
	if sel == nil || sel.CursorFollowSelection() {
		return image.Point{}, false
	}

	return sel.SelectionPoint()
}

// CursorFollowSelection reports whether the real cursor follows the
// selection.
func (s selectionMethods) CursorFollowSelection() (bool, bool) {
	sel := s.session()
	if sel == nil {
		return false, false
	}

	return sel.CursorFollowSelection(), true
}

// ApplyCursorFollowSelection sets or toggles the preference. The virtual
// pointer shows only while the cursor stays put, and turning following on
// moves the cursor to the selection.
func (s selectionMethods) ApplyCursorFollowSelection(desired *bool) (bool, bool) {
	sel := s.session()
	if sel == nil {
		return false, false
	}

	enabled := applyCursorFollow(sel, desired)

	s.afterFollow()
	s.owner.moveCursorToSelection(enabled, sel.SelectionPoint)

	return enabled, true
}

// ActiveCaptureScope reports the scope the open session started from.
func (s selectionMethods) ActiveCaptureScope() string {
	sel := s.session()
	if sel == nil {
		return ""
	}

	return sel.CaptureScope()
}

// gridSession returns grid mode's session state, or nil when none is open.
func (h *handlerState) gridSession() *session.Selection {
	if h.grid == nil || h.grid.Context == nil {
		return nil
	}

	return &h.grid.Context.Selection
}

// recursiveGridSession returns recursive-grid mode's session state, or nil
// when none is open.
func (h *handlerState) recursiveGridSession() *session.Selection {
	if h.recursiveGrid == nil || h.recursiveGrid.Context == nil {
		return nil
	}

	return &h.recursiveGrid.Context.Selection
}

// bisectSession returns bisect mode's session state, or nil when none is
// open.
func (h *handlerState) bisectSession() *session.Selection {
	if h.bisect == nil || h.bisect.Context == nil {
		return nil
	}

	return &h.bisect.Context.Selection
}
