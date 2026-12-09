package modes

import (
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/domain/action"
	"github.com/y3owk1n/neru/internal/domain/event"
	"github.com/y3owk1n/neru/internal/domain/keyvocab"
)

// modifierTogglePrefix aliases keyvocab.ModifierTogglePrefix.
const modifierTogglePrefix = keyvocab.ModifierTogglePrefix

// modifierToggleDebounce is the quiet window after a modifier release before a
// sticky toggle commits. A regular key in the window makes it a combo.
const (
	modifierToggleDebounce = 50 * time.Millisecond
	// Long enough to keep holding the activation chord's modifiers without the
	// release counting as a sticky tap.
	activationModifierSuppressionWindow = 2 * time.Second
)

var modifierToggleMap = map[string]action.Modifiers{
	keyPartCmd:   action.ModCmd,
	keyPartShift: action.ModShift,
	keyPartAlt:   action.ModAlt,
	keyPartCtrl:  action.ModCtrl,
}

var allStickyModifiers = []action.Modifiers{
	action.ModCmd,
	action.ModShift,
	action.ModAlt,
	action.ModCtrl,
}

// parseModifierEvent parses "__modifier_shift_down" style keys into
// (modifier, isDown, ok).
func parseModifierEvent(key string) (action.Modifiers, bool, bool) {
	name, isDown, ok := keyvocab.ParseModifierToggle(key)
	if !ok {
		return 0, false, false
	}

	mod, known := modifierToggleMap[name]

	return mod, isDown, known
}

// handleModifierToggle handles modifier down and up events. A tap with no
// regular key in between toggles the modifier sticky, and another tap clears
// it.
func (h *handlerState) handleModifierToggle(key string) bool {
	if !h.stickyModifiersEnabled() {
		return false
	}

	h.expireSuppressedModifiersIfNeeded()

	mod, isDown, ok := parseModifierEvent(key)
	if !ok {
		return false
	}

	if isDown {
		// Windows repeats a held modifier's down. Ignoring it keeps the first
		// down time, so tap_max_duration measures the whole hold.
		if h.heldModifiers.Has(mod) {
			return true
		}

		if h.suppressedModifiers.Has(mod) {
			// Lets the up handler tell a chord release from a fresh tap.
			if h.modifierFreshPress == nil {
				h.modifierFreshPress = make(map[action.Modifiers]bool)
			}

			h.modifierFreshPress[mod] = true
			h.suppressedModifiers &^= mod
			h.usedInChordModifiers &^= mod
			h.heldModifiers |= mod
			delete(h.pendingModifierKeys, mod)
			h.stopPendingModifierTimer(mod)

			return true
		}

		// Another modifier pressed while a chord's modifiers are suppressed
		// isn't a chord. Make the suppressed ones pending so their ups toggle.
		if h.suppressedModifiers != 0 {
			now := time.Now()

			for _, suppressedMod := range allStickyModifiers {
				if h.suppressedModifiers.Has(suppressedMod) {
					if h.pendingModifierKeys == nil {
						h.pendingModifierKeys = make(map[action.Modifiers]time.Time)
					}

					h.pendingModifierKeys[suppressedMod] = now
				}
			}

			h.suppressedModifiers = 0
			h.usedInChordModifiers = 0
			h.suppressedUntil = time.Time{}
			h.logger.Debug("Suppression cleared by non-chord modifier press, pending keys created")
		}

		if h.pendingModifierKeys == nil {
			h.pendingModifierKeys = make(map[action.Modifiers]time.Time)
		}

		h.heldModifiers |= mod
		h.usedInChordModifiers &^= mod
		h.stopPendingModifierTimer(mod)
		h.pendingModifierKeys[mod] = time.Now()
		h.logger.Debug("Modifier key down", zap.String("modifier", mod.String()))

		return true
	}

	h.heldModifiers &^= mod

	if h.suppressedModifiers.Has(mod) {
		delete(h.pendingModifierKeys, mod)
		h.stopPendingModifierTimer(mod)
		h.usedInChordModifiers &^= mod
		h.suppressedModifiers &^= mod
		h.logger.Debug("Modifier key up ignored (suppressed activation modifier)",
			zap.String("modifier", mod.String()))

		return true
	}

	downTime, pending := h.pendingModifierKeys[mod]
	if !pending {
		// A fresh press while suppressed releases as a tap, or stale
		// suppression would drop it.
		if h.modifierFreshPress[mod] {
			delete(h.modifierFreshPress, mod)

			now := time.Now()

			if h.pendingModifierKeys == nil {
				h.pendingModifierKeys = make(map[action.Modifiers]time.Time)
			}

			h.pendingModifierKeys[mod] = now
			h.scheduleModifierToggle(mod, now)
			h.logger.Debug("Modifier key up (fresh press while suppressed, treating as tap)",
				zap.String("modifier", mod.String()))

			return true
		}

		h.logger.Debug("Modifier key up ignored (no matching pending down)",
			zap.String("modifier", mod.String()),
			zap.Int("pending_count", len(h.pendingModifierKeys)))
		h.usedInChordModifiers &^= mod

		return true
	}

	if h.usedInChordModifiers.Has(mod) {
		delete(h.pendingModifierKeys, mod)
		h.stopPendingModifierTimer(mod)
		h.usedInChordModifiers &^= mod
		h.logger.Debug("Modifier key up ignored (modifier was used in chord)",
			zap.String("modifier", mod.String()))

		return true
	}

	// Reject holds longer than tap_max_duration.
	if maxDur := h.config.StickyModifiers.TapMaxDuration; maxDur > 0 {
		elapsed := time.Since(downTime)
		if elapsed > time.Duration(maxDur)*time.Millisecond {
			delete(h.pendingModifierKeys, mod)
			h.logger.Debug("Modifier tap rejected (held too long)",
				zap.String("modifier", mod.String()),
				zap.Duration("held", elapsed),
				zap.Int("tap_max_duration_ms", maxDur))

			return true
		}
	}

	// Debounce so a remapped follow up key can still turn it into a combo.
	h.scheduleModifierToggle(mod, downTime)

	return true
}

func (h *handlerState) stopPendingModifierTimer(mod action.Modifiers) {
	if h.pendingModifierTimers == nil {
		return
	}

	if existingTimer, exists := h.pendingModifierTimers[mod]; exists {
		existingTimer.Stop()
		delete(h.pendingModifierTimers, mod)
	}
}

// scheduleModifierToggle toggles mod after modifierToggleDebounce unless a
// regular key cancels it.
func (h *handlerState) scheduleModifierToggle(mod action.Modifiers, downTime time.Time) {
	if h.pendingModifierTimers == nil {
		h.pendingModifierTimers = make(map[action.Modifiers]*time.Timer)
	}

	h.stopPendingModifierTimer(mod)

	timerSession := h.modeSession

	h.logger.Debug("Scheduling modifier toggle debounce",
		zap.String("modifier", mod.String()),
		zap.Duration("delay", modifierToggleDebounce))

	timer := time.AfterFunc(modifierToggleDebounce, func() {
		h.outer.mu.Lock()
		defer h.outer.mu.Unlock()
		defer h.notifyDebounceComplete()

		// A timer from an earlier mode session does nothing. Backs up
		// cancelPendingModifierToggle in setAppMode for a timer firing between
		// exit and cancel.
		if h.modeSession != timerSession {
			delete(h.pendingModifierTimers, mod)

			return
		}

		pendingDownTime, stillPending := h.pendingModifierKeys[mod]
		if !stillPending {
			h.logger.Debug("Modifier toggle debounce canceled (regular key intervened)",
				zap.String("modifier", mod.String()))

			delete(h.pendingModifierTimers, mod)

			return
		}

		if !pendingDownTime.Equal(downTime) {
			h.logger.Debug("Modifier toggle debounce skipped (stale timer from rapid double-tap)",
				zap.String("modifier", mod.String()))
			delete(h.pendingModifierTimers, mod)

			return
		}

		delete(h.pendingModifierKeys, mod)
		delete(h.pendingModifierTimers, mod)
		newModifiers := h.modifierState.Toggle(mod)
		isDownNow := newModifiers.Has(mod)
		h.publishStickyModifiers(newModifiers)

		modName := ""
		switch mod {
		case action.ModCmd:
			modName = keyPartCmd
		case action.ModShift:
			modName = keyPartShift
		case action.ModAlt:
			modName = keyPartAlt
		case action.ModCtrl:
			modName = keyPartCtrl
		}

		if modName != "" && h.hasEventTap() {
			h.postModifierEvent(modName, isDownNow)
		}

		h.logger.Debug("Sticky modifier toggled (after debounce)",
			zap.String("modifier", mod.String()),
			zap.String("state", newModifiers.String()))
	})

	h.pendingModifierTimers[mod] = timer
}

// notifyDebounceComplete signals debounceNotify without blocking, for tests.
// It's nil in production.
func (h *handlerState) notifyDebounceComplete() {
	if h.debounceNotify != nil {
		select {
		case h.debounceNotify <- struct{}{}:
		default:
		}
	}
}

// clearStickyModifiers releases posted sticky modifiers and resets state. It
// keeps usedInChordModifiers, which SuppressModifiersForHotkey may have set so
// a mode switch chord's modifier ups don't toggle.
func (h *handlerState) clearStickyModifiers() {
	if h.modifierState == nil {
		return
	}

	mods := h.modifierState.Current()
	if h.hasEventTap() {
		if mods.Has(action.ModCmd) {
			h.postModifierEvent(keyPartCmd, false)
		}

		if mods.Has(action.ModShift) {
			h.postModifierEvent(keyPartShift, false)
		}

		if mods.Has(action.ModAlt) {
			h.postModifierEvent(keyPartAlt, false)
		}

		if mods.Has(action.ModCtrl) {
			h.postModifierEvent(keyPartCtrl, false)
		}
	}

	h.modifierState.Reset()
	h.heldModifiers = 0

	if mods != 0 {
		h.publishStickyModifiers(0)
	}
}

// publishStickyModifiers publishes the sticky modifiers now held. Caller holds
// h.mu, which keeps events in order.
func (h *handlerState) publishStickyModifiers(mods action.Modifiers) {
	h.events.Publish(event.Event{Name: event.StickyModifiers, Modifiers: mods.Canonical()})
}

func (h *handlerState) cancelPendingModifierToggle() {
	if len(h.pendingModifierKeys) > 0 {
		h.pendingModifierKeys = nil
		h.logger.Debug("Modifier tap canceled")
	}

	// Stop every debounce timer.
	for key, timer := range h.pendingModifierTimers {
		timer.Stop()
		delete(h.pendingModifierTimers, key)
	}
}

func (h *handlerState) markHeldModifiersUsedInChord() {
	h.expireSuppressedModifiersIfNeeded()

	for _, mod := range allStickyModifiers {
		if h.heldModifiers.Has(mod) {
			h.usedInChordModifiers |= mod
		}
	}
}

// SuppressModifiersUntilReleased keeps mods from toggling sticky until their
// release, or activationModifierSuppressionWindow if it never comes.
func (h *Handler) SuppressModifiersUntilReleased(mods action.Modifiers) {
	if mods == 0 {
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	h.suppressedModifiers |= mods
	h.suppressedUntil = time.Now().Add(activationModifierSuppressionWindow)

	for _, mod := range allStickyModifiers {
		if mods.Has(mod) {
			delete(h.pendingModifierKeys, mod)
			h.stopPendingModifierTimer(mod)
			// Keep usedInChordModifiers, which SuppressModifiersForHotkey may
			// have set, or a modifier up could toggle sticky. Release or
			// expireSuppressedModifiersIfNeeded clears it.
		}
	}
}

// SuppressModifiersForHotkey suppresses mods from sticky toggle and marks them
// used in a chord, so modifier ups the mode tap already queued don't start a
// debounce. Covers the race between the mode tap and the global hotkey
// goroutine.
func (h *Handler) SuppressModifiersForHotkey(mods action.Modifiers) {
	if mods == 0 {
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	h.suppressedModifiers |= mods
	h.suppressedUntil = time.Now().Add(activationModifierSuppressionWindow)

	for _, mod := range allStickyModifiers {
		if mods.Has(mod) {
			// A stale fresh press flag would toggle on the next cycle.
			delete(h.modifierFreshPress, mod)
			delete(h.pendingModifierKeys, mod)
			h.stopPendingModifierTimer(mod)

			// Catches ups queued before the suppression took effect.
			h.usedInChordModifiers |= mod
		}
	}
}

func (h *handlerState) expireSuppressedModifiersIfNeeded() {
	if h.suppressedModifiers == 0 || h.suppressedUntil.IsZero() {
		return
	}

	if time.Now().Before(h.suppressedUntil) {
		return
	}

	h.suppressedModifiers = 0
	h.suppressedUntil = time.Time{}
	h.usedInChordModifiers = 0
	h.modifierFreshPress = nil
}

func (h *handlerState) stickyModifiersEnabled() bool {
	if h.config == nil {
		return false
	}

	return h.config.StickyModifiers.Enabled
}

func (h *handlerState) stickyModifiers() action.Modifiers {
	if h.modifierState == nil {
		return 0
	}

	return h.modifierState.Current()
}

// StickyModifiers returns the currently active sticky modifiers.
func (h *Handler) StickyModifiers() action.Modifiers {
	return h.stickyModifiers()
}
