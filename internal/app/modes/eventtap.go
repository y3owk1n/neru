package modes

import (
	"context"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/ports"
)

// SetEventTap injects the event tap. Call it before any mode activates. Like
// IPCController.SetInfrastructure.
//
// Every method here tolerates a nil tap. The handler is built in phase 7, the
// tap in phase 8, and tests may have none.
func (h *Handler) SetEventTap(eventTap ports.EventTapPort) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.eventTap = eventTap
}

// hasEventTap reports whether a tap is wired up.
func (h *handlerState) hasEventTap() bool {
	return h.eventTap != nil
}

// eventTapEnabled reports whether keyboard capture is live. False with no
// tap.
func (h *handlerState) eventTapEnabled() bool {
	return h.eventTap != nil && h.eventTap.IsEnabled()
}

// enableEventTap starts keyboard capture.
func (h *handlerState) enableEventTap() {
	if h.eventTap == nil {
		return
	}

	err := h.eventTap.Enable(h.ctx)
	if err != nil {
		h.logger.Error("Failed to enable event tap", zap.Error(err))
	}
}

// disableEventTap stops keyboard capture. It uses a background context since
// it also runs during cleanup, after h.ctx is canceled.
func (h *handlerState) disableEventTap() {
	if h.eventTap == nil {
		return
	}

	err := h.eventTap.Disable(context.Background())
	if err != nil {
		h.logger.Error("Failed to disable event tap", zap.Error(err))
	}
}

// setModifierPassthrough configures whether unbound modifier shortcuts pass
// through to the focused application.
func (h *handlerState) setModifierPassthrough(enabled bool, blacklist []string) {
	if h.eventTap == nil {
		return
	}

	h.eventTap.SetModifierPassthrough(enabled, blacklist)
}

// setInterceptedModifierKeys sets which modifier shortcuts the active mode
// still consumes while passthrough is on.
func (h *handlerState) setInterceptedModifierKeys(keys []string) {
	if h.eventTap == nil {
		return
	}

	h.eventTap.SetInterceptedModifierKeys(keys)
}

// setPassthroughCallback sets the function called when a modifier shortcut
// passes through. Nil clears it.
func (h *handlerState) setPassthroughCallback(callback func()) {
	if h.eventTap == nil {
		return
	}

	h.eventTap.SetPassthroughCallback(callback)
}

// setStickyModifierToggle enables or disables sticky modifier detection.
func (h *handlerState) setStickyModifierToggle(enabled bool) {
	if h.eventTap == nil {
		return
	}

	h.eventTap.SetStickyModifierToggle(enabled)
}

// postModifierEvent simulates a physical modifier press or release.
func (h *handlerState) postModifierEvent(modifier string, isDown bool) {
	if h.eventTap == nil {
		return
	}

	h.eventTap.PostModifierEvent(modifier, isDown)
}
