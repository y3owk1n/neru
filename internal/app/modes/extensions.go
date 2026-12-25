package modes

import (
	"context"
	"image"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/bisect"
)

// Optional Mode extensions, one narrow interface per axis. Read the rules in
// this package's AGENTS.md before adding an axis.

// extensionName names one extension axis. The matrix in extensions_test.go and
// the debug line for a declined effect share it.
type extensionName string

const (
	extensionSelectionTracking extensionName = "selection tracking"
	extensionCellNavigation    extensionName = "cell navigation"
	extensionBisecting         extensionName = "bisecting"
	extensionCursorFollow      extensionName = "cursor follow selection"
	extensionExitSteps         extensionName = "exit step reporting"
	extensionInputEditing      extensionName = "input editing"
	extensionHotkeyOverrides   extensionName = "hotkey override reporting"
	extensionThemeRefresh      extensionName = "theme change refresh"
	extensionScreenRefresh     extensionName = "screen change refresh"
	extensionStrategyReport    extensionName = "strategy reporting"
	extensionScopeReport       extensionName = "capture scope reporting"
	extensionSelectionRegion   extensionName = "selection region reporting"
)

// selectionTracker is a mode that tracks a selection apart from the real
// cursor. Grid, recursive grid and bisect implement it.
type selectionTracker interface {
	// SelectionPoint reports the selection in global coordinates, or false
	// with no session or no selection.
	SelectionPoint() (image.Point, bool)

	// SelectionWrites counts selection sets, including ones to the same
	// point.
	SelectionWrites() uint64

	// ClearSelectionPoint forgets the selection and syncs the virtual
	// pointer. False with no session.
	ClearSelectionPoint() bool

	// PlaceSelectionPoint moves the selection and virtual pointer to point,
	// in global coordinates. The layout stays as is.
	PlaceSelectionPoint(point image.Point)

	// SelectionAnchor reports where indicators anchor when the real cursor
	// isn't following the selection. False means anchor to the cursor.
	//
	// Must be a pure read. It runs in planIndicatorTick, which keeps draws
	// off h.mu.
	SelectionAnchor() (image.Point, bool)
}

// cellNavigator is a mode whose selection can slide between cells without
// changing layer.
type cellNavigator interface {
	// MoveCell slides the selection count cells in dir. The mode refuses a
	// move off screen.
	MoveCell(dir domain.Direction, count int)
}

// bisector is a mode whose region a press cuts to a half or quadrant. Only
// bisect implements it. It is an effect axis, so absence logs
// (activeModeEffect).
type bisector interface {
	// Bisect applies cut count times as one press.
	Bisect(cut bisect.Cut, count int)
}

// cursorFollowSelector is a mode whose session has the cursor follow
// selection preference. Hints, grid, recursive grid and bisect implement it.
type cursorFollowSelector interface {
	// CursorFollowSelection reports the preference, and false as the second
	// value with no session.
	CursorFollowSelection() (bool, bool)

	// ApplyCursorFollowSelection sets the preference to *desired, or toggles
	// it when nil, and reports the result. Setting the current value still
	// applies it, so "on" always ends with the cursor on the selection.
	ApplyCursorFollowSelection(desired *bool) (bool, bool)
}

// exitStepReporter is a mode activated with --on-exit steps, run once its
// pending action completes. Scroll and monitor select don't implement it.
type exitStepReporter interface {
	// ExitSteps returns the session's --on-exit steps, or nil.
	ExitSteps() []string
}

// inputEditor is a mode whose input can be cleared or backspaced in place. An
// effect axis, so absence logs (activeModeEffect).
type inputEditor interface {
	// ResetInput clears input back to the session start. The session stays
	// open.
	ResetInput()

	// Backspace undoes the last unit of input, a character or, for recursive
	// grid, a zoom level.
	Backspace()
}

// hotkeyOverrideReporter is a mode whose config can bind per-app hotkeys. It
// decides on the key path whether to look up the focused app, so keep it a
// cheap config read.
type hotkeyOverrideReporter interface {
	// HasAppHotkeyOverrides reports whether the mode's config binds any
	// per-app hotkey.
	HasAppHotkeyOverrides() bool
}

// themeRefresher is a mode with a themed drawing to repaint after a theme
// change. Scroll doesn't implement it. It is an effect axis, so absence logs
// (activeModeEffect).
type themeRefresher interface {
	// RefreshForThemeChange redraws the mode's Frame. The overlay already
	// resolved the new styles. Returns false with no session or nothing
	// drawn.
	//
	// Caller holds h.mu across the dispatch, so don't re-check the active
	// mode (ADR 0004).
	RefreshForThemeChange() bool
}

// screenRefresher is a mode that must rebuild its drawing after a display
// change. Scroll and monitor select don't implement it. It is an effect axis,
// so absence logs (activeModeEffect).
type screenRefresher interface {
	// RefreshForScreenChange rebuilds the mode against the new bounds and
	// shows it.
	//
	// True means the overlay is sized for the new display, so the caller
	// skips its resize, even if the mode found nothing and exited. False
	// means nothing was rebuilt (feature off or no session).
	//
	// Caller holds h.mu across the dispatch, so don't re-check the active
	// mode (ADR 0004).
	RefreshForScreenChange(ctx context.Context) bool
}

// strategyReporter is a mode that runs an element detection strategy. Only
// hints does. The --strategy cycle list reads it (advanceCycles, handler.go).
type strategyReporter interface {
	// ActiveStrategy returns the session's strategy, or "" with no session.
	ActiveStrategy() string
}

// captureScopeReporter is a mode whose session has a capture scope, screen or
// focused window. The --capture-scope cycle list reads it.
type captureScopeReporter interface {
	// ActiveCaptureScope returns the session's scope, or "" with no session.
	ActiveCaptureScope() string
}

// selectionRegionReporter is a mode whose input narrowed the screen to a
// region. `neru action snap` searches that region.
type selectionRegionReporter interface {
	// SelectionRegion returns the region in global coordinates, or false if
	// nothing is narrowed yet.
	SelectionRegion() (image.Rectangle, bool)
}

// activeModeExtension returns the active mode as extension T, or false if no
// mode is active or it doesn't implement T. T should be one of the interfaces
// above.
func activeModeExtension[T any](h *handlerState) (T, bool) {
	var absent T

	mode, exists := h.modes[h.appState.CurrentMode()]
	if !exists {
		return absent, false
	}

	extension, ok := mode.(T)
	if !ok {
		return absent, false
	}

	return extension, true
}

// activeModeEffect is activeModeExtension for effect axes. When the mode
// doesn't implement T it logs the mode and axis at debug, so a key that did
// nothing shows up in the log. Don't use it for getters.
func activeModeEffect[T any](state *handlerState, axis extensionName) (T, bool) {
	extension, ok := activeModeExtension[T](state)
	if ok {
		return extension, true
	}

	state.logger.Debug(
		"Mode declined action",
		zap.String("mode", domain.ModeString(state.appState.CurrentMode())),
		zap.String("extension", string(axis)),
	)

	return extension, false
}
