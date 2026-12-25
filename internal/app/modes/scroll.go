package modes

import (
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// startInteractiveScroll enters scroll mode and shows the scroll frame.
func (h *handlerState) startInteractiveScroll() {
	h.prepareForModeActivation()

	h.scroll.Context.Reset()

	if h.appState.CurrentMode() != domain.ModeIdle {
		h.cleanupForKeymapModeTransition()
	}

	h.scroll.Context.SetIsActive(true)

	h.enterMode(domain.ModeScroll)

	// The Linux overlay keeps the indicator badges on the screen it was last
	// told about, which may be another mode's or none at all.
	if h.system != nil {
		bounds, err := h.system.ScreenBounds(h.ctx)
		if err == nil {
			h.setScreenBounds(bounds)
		} else if !derrors.IsNotSupported(err) {
			h.logger.Warn("Failed to get screen bounds for scroll", zap.Error(err))
		}
	}

	// Scroll draws nothing, but the frame clears the previous mode's drawing
	// and tells the overlay which mode the indicators name.
	h.showFrame(ports.ScrollFrame{}, "show scroll overlay")

	h.logger.Info("Scroll mode activated")
}

// cleanupForKeymapModeTransition cleans up the current mode on the way into
// scroll or a declared mode. The event tap stays enabled, as in
// exitModeForTransition. Unlike that path it doesn't clear the frame (the next
// one replaces it), doesn't pass through idle, and does reset the suppressed
// modifiers performCommonCleanup keeps. Don't merge the two without handling
// that last difference.
//
// Caller must hold h.mu.
func (h *handlerState) cleanupForKeymapModeTransition() {
	h.logger.Info("Mode exited", zap.String("mode", h.CurrModeString()))

	h.appState.SetModeExitReason(state.ModeExitReasonSwitched)
	h.performModeSpecificCleanup()
	h.stopHeldRepeat()

	if h.refreshHintsTimer != nil {
		h.refreshHintsTimer.Stop()
		h.refreshHintsTimer = nil
	}

	h.hotkeyLastKey = ""
	h.hotkeyLastKeyTime = 0
	h.clearStickyModifiers()
	h.releaseHeldButtons()

	h.suppressedModifiers = 0
	h.suppressedUntil = time.Time{}
	h.cursorState.Reset()

	if h.appState.HotkeyRefreshPending() {
		h.appState.SetHotkeyRefreshPending(false)

		if h.refreshHotkeys != nil {
			go h.refreshHotkeys()
		}
	}
}

// handleGenericScrollKey does nothing. Scroll keys are all hotkeys.
func (h *handlerState) handleGenericScrollKey(_ string) {}
