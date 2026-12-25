package modes

import (
	"context"
	"image"

	"github.com/y3owk1n/neru/v2/internal/domain/bisect"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
)

// Mode, then the optional extensions bisect implements (extensions.go).
var (
	_ Mode                    = (*BisectMode)(nil)
	_ bisector                = (*BisectMode)(nil)
	_ selectionTracker        = (*BisectMode)(nil)
	_ cursorFollowSelector    = (*BisectMode)(nil)
	_ inputEditor             = (*BisectMode)(nil)
	_ hotkeyOverrideReporter  = (*BisectMode)(nil)
	_ themeRefresher          = (*BisectMode)(nil)
	_ screenRefresher         = (*BisectMode)(nil)
	_ captureScopeReporter    = (*BisectMode)(nil)
	_ selectionRegionReporter = (*BisectMode)(nil)
)

// BisectMode implements the Mode interface for bisection navigation.
type BisectMode struct {
	baseMode
	selectionMethods
}

// NewBisectMode creates a new bisect mode implementation.
func NewBisectMode(handler *handlerState) *BisectMode {
	return &BisectMode{
		baseMode:       newBaseMode(handler, "BisectMode"),
		owner:          handler,
		session:        handler.bisectSession,
		refreshPointer: handler.refreshBisectVirtualPointer,
		afterFollow:    handler.updateBisectOverlay,
	}
}

// Activate enters bisect mode over the screen or the focused window.
func (m *BisectMode) Activate(activation modecmd.Activation) {
	m.handler.startBisect(activation)
}

// HandleKey does nothing. Bisect keys all live in its hotkey table.
func (m *BisectMode) HandleKey(_ string) {}

// RefreshForMonitorMove remaps the region onto the display the cursor moved
// to.
func (m *BisectMode) RefreshForMonitorMove(_ context.Context, targetBounds image.Rectangle) {
	m.handler.refreshBisectForMonitorMove(targetBounds)
}

// RefreshForThemeChange redraws the region in the new colors. Returns false
// with no session.
func (m *BisectMode) RefreshForThemeChange() bool {
	if m.handler.bisect == nil || m.handler.bisect.Region == nil {
		return false
	}

	m.handler.updateBisectOverlay()

	return true
}

// RefreshForScreenChange remaps the region onto the changed display. With
// bisect disabled it returns false and the caller resizes the overlay.
func (m *BisectMode) RefreshForScreenChange(_ context.Context) bool {
	if m.handler.config == nil || !m.handler.config.Bisect.Enabled || m.handler.bisect == nil {
		return false
	}

	m.handler.refreshBisectForScreenChange()

	return true
}

// Exit tears bisect mode down.
func (m *BisectMode) Exit() {
	m.handler.cleanupBisectMode()
}

// Bisect applies cut count times as one press and moves the cursor to the
// remaining center.
func (m *BisectMode) Bisect(cut bisect.Cut, count int) {
	m.handler.bisectCut(cut, count)
}

// ResetInput puts the region back over the whole capture area.
func (m *BisectMode) ResetInput() {
	if m.handler.bisect == nil || m.handler.bisect.Region == nil {
		return
	}

	m.handler.bisect.Region.Reset()
	m.handler.settleBisect("Failed to move cursor after bisect reset")
}

// Backspace undoes the last cut, if any.
func (m *BisectMode) Backspace() {
	if m.handler.bisect == nil || m.handler.bisect.Region == nil ||
		!m.handler.bisect.Region.Backtrack() {
		return
	}

	m.handler.settleBisect("Failed to move cursor after bisect backspace")
}

// SelectionRegion reports the region the cuts left. False before the first
// cut.
func (m *BisectMode) SelectionRegion() (image.Rectangle, bool) {
	if m.handler.bisect == nil || m.handler.bisect.Region == nil ||
		m.handler.bisect.Region.Depth() == 0 {
		return image.Rectangle{}, false
	}

	return m.handler.bisect.Region.Bounds().Add(m.handler.screenBounds.Min), true
}

// HasAppHotkeyOverrides reports whether [bisect.app_configs] binds any
// per-app hotkey.
func (m *BisectMode) HasAppHotkeyOverrides() bool {
	if m.handler.config == nil {
		return false
	}

	return m.handler.config.Bisect.HasAppHotkeyOverrides()
}
