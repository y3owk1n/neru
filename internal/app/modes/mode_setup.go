package modes

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/event"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
)

// CurrModeString returns the current mode as a string.
func (h *handlerState) CurrModeString() string {
	return domain.ModeString(h.appState.CurrentMode())
}

func (h *handlerState) setAppMode(mode domain.Mode) {
	// Read the exit reason before SetMode clears it.
	reason := h.appState.PendingModeExitReason()

	h.modeSession++
	h.appState.SetMode(mode)

	// A new mode forgets copy_text's last selection. Idle keeps it for steps
	// that run after the exit.
	if mode != domain.ModeIdle {
		h.hintSelected = false
		h.selectedHintText = ""
	}

	// A transition's idle publishes nothing. The old mode's exit goes out when
	// the next mode opens, or from the release if none does.
	if !h.switchPending {
		h.publishModeChange(reason)
	} else if mode != domain.ModeIdle {
		h.publishSwitch(state.ModeExitReasonSwitched)
	}

	// The hotkey path suppresses the activation chord's own modifiers.
	if h.modifierState != nil {
		h.clearStickyModifiers()
	}

	h.cancelPendingModifierToggle()

	// Settle now, where asking the platform for the focused app is allowed,
	// so later keystrokes have nothing to ask (ADR 0005).
	h.settledKeymap()

	h.syncModifierPassthrough(mode)
	h.syncStickyModifierToggle(mode)
}

// publishModeChange publishes the last reported mode's exit and the current
// mode's entry when their names differ. Names, so two declared modes count as
// different.
func (h *handlerState) publishModeChange(reason state.ModeExitReason) {
	idle := domain.ModeString(domain.ModeIdle)

	exitAction := h.exitAction
	h.exitAction = ""

	current := h.appState.ModeName()
	if current == h.publishedMode {
		return
	}

	if h.publishedMode != idle {
		exit := event.Event{
			Name:   event.ModeExit,
			Mode:   h.publishedMode,
			Reason: exitReason(reason),
		}
		if exit.Reason == event.ExitCompleted {
			exit.Action = exitAction
		}

		h.events.Publish(exit)
	}

	if current != idle {
		h.events.Publish(event.Event{Name: event.ModeEnter, Mode: current})
	}

	h.publishedMode = current
}

// publishSwitch publishes a transition's held exit with reason, then the
// current mode's entry. Unlike publishModeChange it publishes even when names
// match, since reopening a mode (the monitor picker) is a real exit and entry.
func (h *handlerState) publishSwitch(reason state.ModeExitReason) {
	idle := domain.ModeString(domain.ModeIdle)

	h.switchPending = false
	h.exitAction = ""

	if h.publishedMode != idle {
		h.events.Publish(event.Event{
			Name:   event.ModeExit,
			Mode:   h.publishedMode,
			Reason: exitReason(reason),
		})
	}

	current := h.appState.ModeName()
	if current != idle {
		h.events.Publish(event.Event{Name: event.ModeEnter, Mode: current})
	}

	h.publishedMode = current
}

// exitReason maps an exit reason to its event value. No reason (Escape) means
// canceled, matching wait_for_mode_exit --bail.
func exitReason(reason state.ModeExitReason) event.ExitReason {
	switch reason {
	case state.ModeExitReasonCompleted:
		return event.ExitCompleted
	case state.ModeExitReasonSwitched:
		return event.ExitSwitched
	case state.ModeExitReasonNone, state.ModeExitReasonCancelled:
		return event.ExitCancelled
	}

	return event.ExitCancelled
}

func (h *handlerState) syncStickyModifierToggle(mode domain.Mode) {
	if !h.hasEventTap() {
		return
	}

	// Sticky modifiers need the keyboard captured, which every mode but idle
	// does.
	isNavMode := mode != domain.ModeIdle

	enabled := isNavMode && h.config != nil && h.config.StickyModifiers.Enabled

	h.setStickyModifierToggle(enabled)
}

// SetModeIdle switches to idle, disables the event tap and clears the overlay.
//
// NOTE: every appState.SetMode() caller must also call
// syncModifierPassthrough() with the same mode. See performCommonCleanup and
// enterMode.
func (h *Handler) SetModeIdle() {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.setAppMode(domain.ModeIdle)

	if h.hasEventTap() {
		h.disableEventTap()
	}

	h.clearOverlayFrame()
}

// enterMode sets the mode and enables the event tap. The overlay is shown when
// the mode's Frame is drawn. Caller must hold h.mu.
func (h *handlerState) enterMode(appMode domain.Mode) {
	h.setAppMode(appMode)

	if h.hasEventTap() {
		h.enableEventTap()
	}
}

// activateModeBase performs common activation steps for all modes.
//
//nolint:unparam // every mode enters with the move-mouse action and no app scope today. The parameters are the seam a mode that differs would use
func (h *handlerState) activateModeBase(
	modeName string,
	enabled bool,
	actionEnum action.Type,
	bundleID string,
) (action.Type, bool) {
	err := h.validateModeActivation(bundleID, modeName, enabled)
	if err != nil {
		h.logger.Debug("Mode activation refused", zap.String("mode", modeName), zap.Error(err))

		h.activationRefusal = err

		return action.TypeMoveMouse, false
	}

	h.prepareForModeActivation()

	// Drawing the Frame sizes the overlay, so don't size it here.

	return actionEnum, true
}

// SetModeHints enters hints mode and enables the event tap. The overlay comes
// up with the mode's Frame.
func (h *Handler) SetModeHints() {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.enterMode(domain.ModeHints)
}

// SetModeGrid enters grid mode and enables the event tap. The overlay comes up
// with the mode's Frame.
func (h *Handler) SetModeGrid() {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.enterMode(domain.ModeGrid)
}

// SetModeRecursiveGrid enters recursive grid mode and enables the event tap.
// The overlay comes up with the mode's Frame.
func (h *Handler) SetModeRecursiveGrid() {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.enterMode(domain.ModeRecursiveGrid)
}

// SetModeScroll enters scroll mode and enables the event tap. The overlay
// comes up with the mode's Frame.
func (h *Handler) SetModeScroll() {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.enterMode(domain.ModeScroll)
}

// activationLogFields returns a grid mode's activation log fields: action and
// scope, plus --action and --repeat when given.
func activationLogFields(actionString, scope string, activation modecmd.Activation) []zap.Field {
	fields := []zap.Field{
		zap.String("action", actionString),
		zap.String("scope", scope),
	}

	if activation.Action != nil {
		fields = append(fields,
			zap.String("pending_action", *activation.Action),
			zap.Bool("repeat", activation.Repeat != nil && *activation.Repeat))
	}

	return fields
}
