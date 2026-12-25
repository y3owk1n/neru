package modes

import (
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
)

const (
	// postActionSettleDelay gives slow apps (Electron, web views) time to handle
	// the mouse up before the cursor moves back. Without it they miss clicks.
	postActionSettleDelay = 75 * time.Millisecond
)

// ExitMode exits the current mode. Safe to call from any goroutine.
func (h *Handler) ExitMode() {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.exitMode()
}

// exitMode exits the current mode and releases the keyboard. Caller must hold
// h.mu.
func (h *handlerState) exitMode() {
	h.exitCurrentMode(false)
}

// exitModeForTransition exits the current mode but keeps the keyboard
// captured, so keys typed while the next mode activates don't reach the
// focused app. A key that gets to the handler before the activation takes h.mu
// still goes to the old mode. Caller must hold h.mu.
//
// Call it only as
//
//	defer h.exitModeForTransition()()
//
// The release at return runs only if no mode was entered.
// mode_transition_release_test.go enforces this form (ADR 0011).
func (h *handlerState) exitModeForTransition() func() {
	h.switchPending = h.appState.CurrentMode() != domain.ModeIdle
	h.exitCurrentMode(true)

	return h.releaseKeyboardIfNoModeEntered
}

// exitCurrentMode does the work of both exits. keepEventTap picks which.
// Caller must hold h.mu.
func (h *handlerState) exitCurrentMode(keepEventTap bool) {
	if h.appState.CurrentMode() == domain.ModeIdle {
		return
	}

	exited := h.CurrModeString()

	// wait_for_mode_exit --bail treats a switch as a bail. publishSwitch tells
	// the event stream once the next mode opens or fails.
	if keepEventTap {
		h.appState.SetModeExitReason(state.ModeExitReasonSwitched)
	}

	h.performModeSpecificCleanup()
	h.performCommonCleanup(keepEventTap)
	h.handleCursorRestoration()

	h.logger.Info("Mode exited", zap.String("mode", exited))
}

// releaseKeyboardIfNoModeEntered releases the capture exitModeForTransition
// kept if no mode was entered, and reports the exit as canceled. It is
// deferred so no abandon path leaves the daemon idle with the keyboard
// grabbed. Keys typed meanwhile are dropped with the tap's queue, never sent
// to the app. Caller must hold h.mu.
func (h *handlerState) releaseKeyboardIfNoModeEntered() {
	if h.switchPending {
		h.publishSwitch(state.ModeExitReasonCancelled)
	}

	if !h.eventTapEnabled() || h.appState.CurrentMode() != domain.ModeIdle {
		return
	}

	h.logger.Debug("Mode transition abandoned; releasing the keyboard it kept")

	h.disableEventTap()
}

// performModeSpecificCleanup runs the active mode's Exit.
func (h *handlerState) performModeSpecificCleanup() {
	mode, exists := h.modes[h.appState.CurrentMode()]
	if !exists {
		h.cleanupDefaultMode()

		return
	}

	mode.Exit()
}

// cleanupHintsMode resets hints state on exit.
func (h *handlerState) cleanupHintsMode() {
	h.stopWatchingUI()

	h.hintLabelSelectionPending = false

	resetErr := h.hints.Context.Reset()
	if resetErr != nil {
		h.logger.Error("Failed to reset hints context", zap.Error(resetErr))
	}

	h.cycleHintIndex = -1

	// Stop polling before the frame is cleared, or a late tick redraws the
	// indicator.
	h.stopIndicatorPolling()
}

// cleanupDefaultMode is the exit for a mode with no implementation.
// performCommonCleanup clears the frame.
func (h *handlerState) cleanupDefaultMode() {}

// cleanupGridMode resets grid state on exit.
func (h *handlerState) cleanupGridMode() {
	// Not Context.Reset(), which nils gridInstance. It is wired once in
	// component_factory.go, so the next activation would dereference nil.
	h.grid.Context.SetPendingAction(nil)
	h.grid.Context.SetOnExit(nil)
	h.grid.Context.SetRepeat(false)

	if h.grid.Manager != nil {
		h.grid.Manager.ResetSilent()
	}

	// The frame clear in performCommonCleanup resets the overlay's grid state.
	// Doing it here repainted the grid twice (#1492).

	// Stop polling before the frame is cleared, or a late tick redraws the
	// indicator.
	h.stopIndicatorPolling()
}

// performCommonCleanup runs the exit steps every mode shares. keepEventTap
// keeps the keyboard captured for a transition.
func (h *handlerState) performCommonCleanup(keepEventTap bool) {
	h.stopIndicatorPolling()
	h.stopHeldRepeat()
	// No key ups arrive once the tap is down, so release glide keys now.
	h.motion.ReleaseAll()
	h.clearOverlayFrame()

	// Stop any pending hints refresh timer to prevent re-activation after exit
	if h.refreshHintsTimer != nil {
		h.refreshHintsTimer.Stop()
		h.refreshHintsTimer = nil
	}

	h.hotkeyLastKey = ""
	h.hotkeyLastKeyTime = 0

	// Release sticky modifiers before the tap goes down. On Wayland a later key
	// up reaches the overlay and leaves the modifier stuck in the app.
	h.clearStickyModifiers()

	if !keepEventTap && h.hasEventTap() {
		h.disableEventTap()
	}

	h.releaseHeldButtons()

	h.setAppMode(domain.ModeIdle)

	// Keep suppressedModifiers. The chord's modifier key ups arrive after the
	// switch, and clearing them here makes the next chord toggle a sticky
	// modifier. expireSuppressedModifiersIfNeeded clears them after 2s.

	// If a hotkey refresh was deferred while in an active mode, perform it now
	if h.appState.HotkeyRefreshPending() {
		h.appState.SetHotkeyRefreshPending(false)

		if h.refreshHotkeys != nil {
			go h.refreshHotkeys()
		}
	}
}

// handleCursorRestoration resets cursor and scroll state on exit.
func (h *handlerState) handleCursorRestoration() {
	h.cursorState.Reset()

	h.scroll.Context.Reset()
}

// releaseHeldButtons releases any button an interrupted drag left down. The
// error is only logged since callers are already cleaning up.
func (h *handlerState) releaseHeldButtons() {
	if h.actionService == nil {
		return
	}

	err := h.actionService.ReleaseHeldButtons(h.ctx)
	if err != nil {
		h.logger.Debug("Failed to release held mouse buttons", zap.Error(err))
	}
}
