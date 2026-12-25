package modes

import (
	"context"
	"image"

	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
)

// Mode, then the optional extensions scroll mode implements (extensions.go).
var (
	_ Mode                   = (*ScrollMode)(nil)
	_ hotkeyOverrideReporter = (*ScrollMode)(nil)
)

// ScrollMode implements the Mode interface for scroll-based navigation.
type ScrollMode struct {
	baseMode
}

// NewScrollMode creates a new scroll mode implementation.
func NewScrollMode(handler *handlerState) *ScrollMode {
	return &ScrollMode{
		baseMode: newBaseMode(handler, "ScrollMode"),
	}
}

// Activate enters scroll mode. It reads no flags. The handler handles --toggle
// before this runs.
func (m *ScrollMode) Activate(_ modecmd.Activation) {
	m.handler.startInteractiveScroll()
	m.handler.startIndicatorPolling(domain.ModeScroll)
}

// HandleKey processes a key press within scroll mode.
func (m *ScrollMode) HandleKey(key string) {
	m.handler.handleGenericScrollKey(key)
}

// RefreshForMonitorMove switches the overlay back to scroll on the new
// display. On Linux the mode indicators show only while the surface is up.
func (m *ScrollMode) RefreshForMonitorMove(_ context.Context, _ image.Rectangle) {
	m.handler.refreshScrollForMonitorMove()
}

// Exit tears scroll mode down.
func (m *ScrollMode) Exit() {
	// Stop polling before common cleanup clears the frame, or a late tick
	// puts an indicator back.
	m.handler.stopIndicatorPolling()
	m.handler.stopHeldRepeat()

	if m.handler.scroll != nil && m.handler.scroll.Context != nil {
		m.handler.scroll.Context.Reset()
	}
	// Reset so the next mode restores the cursor correctly.
	if m.handler.cursorState != nil {
		m.handler.cursorState.Reset()
	}
}

// HasAppHotkeyOverrides reports whether [scroll.apps] binds any per-app hotkey.
func (m *ScrollMode) HasAppHotkeyOverrides() bool {
	if m.handler.config == nil {
		return false
	}

	return m.handler.config.Scroll.HasAppHotkeyOverrides()
}
