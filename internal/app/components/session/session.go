// Package session holds the state the mode contexts share. That is the
// pending action, and for the selection modes the selection point.
package session

import "image"

// Pending is the action a mode runs when its selection completes.
type Pending struct {
	pendingAction         *string
	pendingModifier       *string
	onExit                []string
	repeat                bool
	cursorFollowSelection bool
}

// SetPendingAction sets the action to execute when mode selection is complete.
func (p *Pending) SetPendingAction(action *string) {
	p.pendingAction = action
}

// PendingAction returns the pending action to execute.
func (p *Pending) PendingAction() *string {
	return p.pendingAction
}

// SetOnExit sets the action steps to run when the pending action is fulfilled
// and the mode exits back to idle through the action path.
func (p *Pending) SetOnExit(onExit []string) {
	p.onExit = onExit
}

// OnExit returns the action steps to run once the pending action is fulfilled.
func (p *Pending) OnExit() []string {
	return p.onExit
}

// SetPendingModifier sets the modifier keys to apply when the pending action fires.
func (p *Pending) SetPendingModifier(modifier *string) {
	p.pendingModifier = modifier
}

// PendingModifier returns the modifier keys to apply when the pending action fires.
func (p *Pending) PendingModifier() *string {
	return p.pendingModifier
}

// SetRepeat sets whether the mode should re-activate after performing the action.
func (p *Pending) SetRepeat(repeat bool) {
	p.repeat = repeat
}

// Repeat returns whether the mode should re-activate after performing the action.
func (p *Pending) Repeat() bool {
	return p.repeat
}

// SetCursorFollowSelection sets whether live selection updates should move the real cursor.
func (p *Pending) SetCursorFollowSelection(cursorFollowSelection bool) {
	p.cursorFollowSelection = cursorFollowSelection
}

// CursorFollowSelection returns whether live selection updates should move the real cursor.
func (p *Pending) CursorFollowSelection() bool {
	return p.cursorFollowSelection
}

// ToggleCursorFollowSelection flips the live cursor tracking state and returns the new value.
func (p *Pending) ToggleCursorFollowSelection() bool {
	p.cursorFollowSelection = !p.cursorFollowSelection

	return p.cursorFollowSelection
}

// Reset clears the pending action and its options.
func (p *Pending) Reset() {
	p.pendingAction = nil
	p.pendingModifier = nil
	p.onExit = nil
	p.repeat = false
	p.cursorFollowSelection = false
}

// Selection is the session state of a mode that narrows to a point: grid,
// recursive grid and bisect.
type Selection struct {
	Pending

	captureScope  string
	selectedPoint image.Point
	hasSelection  bool
	// selectionWrites counts every SetSelectionPoint, so a caller can tell
	// that a step set the selection even when it set the same point.
	selectionWrites uint64
}

// SetSelectionPoint stores the active selection point for the mode.
func (s *Selection) SetSelectionPoint(point image.Point) {
	s.selectedPoint = point
	s.hasSelection = true
	s.selectionWrites++
}

// SelectionWrites reports how many times the selection point has been set.
func (s *Selection) SelectionWrites() uint64 {
	return s.selectionWrites
}

// ClearSelectionPoint removes the active selection point for the mode.
func (s *Selection) ClearSelectionPoint() {
	s.selectedPoint = image.Point{}
	s.hasSelection = false
}

// SelectionPoint returns the active selection point for the mode, if any.
func (s *Selection) SelectionPoint() (image.Point, bool) {
	return s.selectedPoint, s.hasSelection
}

// SetCaptureScope records which region the session started from, screen or
// window. A repeat, a screen change and a --capture-scope cycle list read it.
func (s *Selection) SetCaptureScope(scope string) {
	s.captureScope = scope
}

// CaptureScope returns which region the session started from.
func (s *Selection) CaptureScope() string {
	return s.captureScope
}

// Reset clears the pending action, the capture scope and the selection point.
// It leaves the write count alone.
func (s *Selection) Reset() {
	s.Pending.Reset()
	s.captureScope = ""
	s.ClearSelectionPoint()
}
