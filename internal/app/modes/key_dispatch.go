package modes

import (
	"context"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/app/heldrepeat"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/action"
	"github.com/y3owk1n/neru/internal/domain/keyvocab"
)

const (
	hotkeySequenceTimeout = 500 * time.Millisecond
)

// keyUpPrefix aliases the shared wire vocabulary the event taps emit.
const keyUpPrefix = keyvocab.KeyUpPrefix

const (
	keyPartCmd    = "cmd"
	keyPartShift  = "shift"
	keyPartAlt    = "alt"
	keyPartCtrl   = "ctrl"
	keyPartOption = "option"
)

// HandleFedKeyPress dispatches an IPC fed key as a press and release. A fed
// key gets no key up from the tap, so a held repeat it starts is stopped by a
// synthetic release after one fire. A repeat already running belongs to a
// physical key and is left alone. Both run in one hold of h.mu.
func (h *Handler) HandleFedKeyPress(key string) {
	// Key up matches on the base key without modifiers.
	base := key
	if i := strings.LastIndex(base, "+"); i >= 0 {
		base = base[i+1:]
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	repeatBefore := h.heldRepeatingKey

	// A fed key never glides, since no real release will come.
	h.trackSelection(func() {
		h.fedPress = true
		h.handleKeyPress(key)
		h.fedPress = false

		// Release only a repeat this press started.
		if repeatBefore == "" && h.heldRepeatingKey != "" {
			h.handleKeyPress(keyUpPrefix + base)
		}
	})
}

// HandleKeyPress dispatches key events by current mode.
func (h *Handler) HandleKeyPress(key string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.trackSelection(func() { h.handleKeyPress(key) })
}

// HandleTypedKeyPress is HandleKeyPress with the character the key types, ""
// for none. Hint search and vim type that character, and a binding written
// with it (Shift+:, the old Linux name) still matches.
func (h *Handler) HandleTypedKeyPress(key, text string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.typedText = text
	defer func() { h.typedText = "" }()

	h.trackSelection(func() { h.handleKeyPress(key) })
}

// handleKeyPress dispatches one key. Caller must hold h.mu.
func (h *handlerState) handleKeyPress(key string) {
	// Key ups carry the bare key name, so compare the base key, ignoring case.
	if releasedKey, ok := strings.CutPrefix(key, keyUpPrefix); ok {
		h.motion.Release(motionKeyOf(releasedKey))

		if h.heldRepeatingKey != "" {
			baseHeld := h.heldRepeatingKey
			if i := strings.LastIndex(baseHeld, "+"); i >= 0 {
				baseHeld = baseHeld[i+1:]
			}

			if strings.EqualFold(releasedKey, baseHeld) {
				h.stopHeldRepeat()
			}
		}

		return
	}

	// Ctrl plus a key with no name is a chord, so Ctrl doesn't go sticky.
	if key == keyvocab.UnnamedKeyEvent {
		h.markHeldModifiersUsedInChord()
		h.cancelPendingModifierToggle()

		return
	}

	// Drop OS key repeats while our own held repeat or glide runs.
	// heldRepeatingKey is stored with sticky modifiers stripped.
	if h.heldRepeatingKey != "" || h.motion != nil {
		suppressKey := key

		activeMods := h.stickyModifiers()
		if activeMods != 0 && !strings.HasPrefix(suppressKey, modifierTogglePrefix) {
			suppressKey = h.stripStickyModifiersFromKey(suppressKey, activeMods)
		}

		if suppressKey == h.heldRepeatingKey {
			return
		}

		if h.motion.IsHeld(motionKeyOf(suppressKey)) {
			return
		}
	}

	if h.appState.CurrentMode() == domain.ModeHints &&
		h.hints != nil && h.hints.Context != nil && h.hints.Context.SearchActive() {
		h.handleSearchInputKey(key)

		return
	}

	// A non-modifier key cancels a pending modifier tap (Shift+L).
	if !strings.HasPrefix(key, modifierTogglePrefix) {
		h.markHeldModifiersUsedInChord()
		h.cancelPendingModifierToggle()
	}

	if h.handleModifierToggle(key) {
		return
	}

	rawKey := key

	// Sticky modifiers are posted to the OS for apps, so strip them before
	// resolving Neru's bindings.
	activeMods := h.stickyModifiers()
	if activeMods != 0 && !strings.HasPrefix(key, modifierTogglePrefix) {
		key = h.stripStickyModifiersFromKey(key, activeMods)
	}

	// The typed character includes a sticky Shift, so drop it with the strip.
	if rawKey != key {
		h.typedText = ""
	}

	// A hint character with a select_with modifier held types into the label
	// before bindings are checked. Only physically held modifiers count.
	if h.routeSelectWithLabelKey(key) {
		return
	}

	// With sticky modifiers stripped, resolve with the stripped key only, or a
	// sticky Ctrl would turn "c" into "Ctrl+c".
	if rawKey != key {
		if actions, bindKey, modeName, ok := h.handleHotkey(key); ok {
			if len(actions) > 0 {
				h.maybeStartHeldRepeat(key, bindKey, modeName, actions)
			}

			return
		}
	} else if actions, bindKey, modeName, ok := h.handleHotkey(rawKey); ok {
		if len(actions) > 0 {
			h.maybeStartHeldRepeat(rawKey, bindKey, modeName, actions)
		}

		return
	}

	// A modifier still held, such as the Shift of Shift+I starting a drag,
	// turns Escape into a chord. With nothing bound to it, it does what Escape
	// does.
	if strings.HasSuffix(keyvocab.NormalizeKeyForComparison(key), "+"+keyvocab.KeyNameEscape) {
		chord := key
		key = config.KeyDisplayEscape

		if actions, bindKey, modeName, ok := h.handleHotkey(key); ok {
			// Hold under the chord, since its OS repeats arrive as the chord.
			if len(actions) > 0 {
				h.maybeStartHeldRepeat(chord, bindKey, modeName, actions)
			}

			return
		}
	}

	h.handleModeSpecificKey(key)
}

// handleModeSpecificKey handles mode-specific key processing.
func (h *handlerState) handleModeSpecificKey(key string) {
	mode, exists := h.modes[h.appState.CurrentMode()]
	if !exists {
		return
	}

	mode.HandleKey(key)
}

// activeModeHasAppHotkeyOverrides reports whether the active mode has per-app
// hotkeys. Without them the keymap doesn't depend on the focused app.
func (h *handlerState) activeModeHasAppHotkeyOverrides() bool {
	reporter, ok := activeModeExtension[hotkeyOverrideReporter](h)
	if !ok {
		return false
	}

	return reporter.HasAppHotkeyOverrides()
}

// ModeHotkeyOverride returns the active mode's steps for key, or nil, false in
// idle or when the mode doesn't bind it. The global hotkey path calls it so a
// mode's binding takes precedence over a global one on the same chord.
func (h *Handler) ModeHotkeyOverride(key string) ([]string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.appState.CurrentMode() == domain.ModeIdle || h.vimTyping() {
		return nil, false
	}

	binding, ok := h.settledKeymap().Lookup(keyvocab.NormalizeKeyForComparison(key))
	if !ok {
		return nil, false
	}

	return binding.Steps, true
}

// vimTyping reports whether vim is typing into the app. Then [vim.hotkeys]
// keys type and only the global fallback (chords and function keys) fires.
// Caller must hold h.mu.
func (h *handlerState) vimTyping() bool {
	return h.appState.CurrentMode() == domain.ModeVim && h.vim != nil && h.vim.typing
}

// stripStickyModifiersFromKey removes the active sticky modifiers from key.
func (h *handlerState) stripStickyModifiersFromKey(key string, mods action.Modifiers) string {
	parts := strings.Split(key, "+")
	if len(parts) <= 1 {
		return key
	}

	var newParts []string

	for i, part := range parts {
		if i < len(parts)-1 {
			lowerPart := strings.ToLower(part)

			if lowerPart == keyPartCmd && mods.Has(action.ModCmd) {
				continue
			}

			if lowerPart == keyPartShift && mods.Has(action.ModShift) {
				continue
			}

			if lowerPart == keyPartAlt && mods.Has(action.ModAlt) {
				continue
			}

			if lowerPart == keyPartCtrl && mods.Has(action.ModCtrl) {
				continue
			}

			if lowerPart == keyPartOption && mods.Has(action.ModAlt) {
				continue
			}
		}

		newParts = append(newParts, part)
	}

	return strings.Join(newParts, "+")
}

// handleHotkey runs the settled keymap's binding for key, if any. It returns
// the steps, bind key, the mode they ran under and whether the key was
// consumed. A sequence start (Phase 3) returns nil steps and true. The held
// repeat reuses the returned mode for its slot. Asks the OS nothing
// (ADR 0005). Caller must hold h.mu.
func (h *handlerState) handleHotkey(key string) (
	[]string, string, string, bool,
) {
	if h.executeActionSequence == nil {
		return nil, "", "", false
	}

	keymap, globalHotkeys := h.settledKeymaps()

	if h.vimTyping() {
		keymap = config.Keymap{}
	}

	if keymap.Len() == 0 && globalHotkeys.Len() == 0 {
		return nil, "", "", false
	}

	currentModeName := domain.ModeString(h.appState.CurrentMode())
	normalizedKey := keyvocab.NormalizeKeyForComparison(key)

	// Phase 1: complete pending sequence if available and still valid.
	if h.hotkeyLastKey != "" {
		pending := h.hotkeyLastKey
		pendingAt := h.hotkeyLastKeyTime
		h.hotkeyLastKey = ""
		h.hotkeyLastKeyTime = 0

		if pendingAt > 0 && time.Since(time.Unix(0, pendingAt)) <= hotkeySequenceTimeout {
			if binding, ok := keymap.LookupSequence(pending + normalizedKey); ok {
				h.dispatchHotkeyActions(currentModeName, binding.Key, key, binding.Steps)

				return binding.Steps, binding.Key, currentModeName, true
			}
		}

		// Incomplete sequence. The first key is dropped and this one goes
		// through Phase 2/3.
	}

	// A binding may name the typed character (Shift+:), as Linux did before
	// Shift left key names. Deprecated, removed in v2.
	candidates := [...]string{normalizedKey, ""}
	if chord := keyvocab.TypedChord(key, h.typedText); chord != "" {
		candidates[1] = keyvocab.NormalizeKeyForComparison(chord)
	}

	// Phase 2: direct single-key match. Phase 2b: a global [hotkeys] chord
	// the mode doesn't bind. On Linux the exclusive capture means nothing
	// else would run it (settledKeymaps).
	for _, table := range [...]config.Keymap{keymap, globalHotkeys} {
		for _, candidate := range candidates {
			if candidate == "" {
				continue
			}

			if binding, ok := table.Lookup(candidate); ok {
				h.dispatchHotkeyActions(currentModeName, binding.Key, key, binding.Steps)

				return binding.Steps, binding.Key, currentModeName, true
			}
		}
	}

	// Phase 3: start a new sequence for two-letter bindings.
	if keymap.IsSequenceStart(normalizedKey) {
		h.hotkeyLastKey = normalizedKey
		h.hotkeyLastKeyTime = time.Now().UnixNano()

		return nil, "", "", true
	}

	return nil, "", "", false
}

func (h *handlerState) dispatchHotkeyActions(
	modeName string,
	bindKey string,
	rawKey string,
	actions []string,
) {
	// A gliding key moves the cursor while down and skips its discrete step.
	if h.startMotion(rawKey, actions) {
		return
	}

	// One sequence per binding at a time. A press during a run is dropped, or
	// overlapping runs share the cursor slot and interleave mouse down and up
	// (pan drift). Fed keys take no slot, since scripts send them faster than
	// sequences finish.
	slot := newSequenceSlot(modeName, bindKey)

	claimed := !h.fedPress
	if claimed && !h.beginSequence(slot) {
		h.logger.Debug("Dropped a repeat of a binding still running",
			zap.String("mode", modeName),
			zap.String("bind_key", bindKey))

		return
	}

	h.logger.Debug("Hotkey matched",
		zap.String("mode", modeName),
		zap.String("bind_key", bindKey),
		zap.Int("action_count", len(actions)))

	// No SuppressModifiersForHotkey here, it would deadlock under h.mu. The
	// global tap takes mode switch chords first, and hotkeys.go suppresses for
	// those (dispatchModeAwareHeldHotkey, dispatchModeAwareHotkeyAsync).

	// Run off h.mu. A step may call ActivateMode, which takes it.
	capturedKey := bindKey

	capturedActions := append([]string(nil), actions...)

	go h.runSequence(slot, capturedKey, capturedActions, claimed)
}

// sequenceSlot keys the single-flight guard by mode and key, joined by NUL.
// Space in grid and Space in hints are separate slots.
type sequenceSlot string

// newSequenceSlot builds the slot for a press of bindKey in modeName.
func newSequenceSlot(modeName, bindKey string) sequenceSlot {
	return sequenceSlot(modeName + "\x00" + bindKey)
}

// runSequence runs one action sequence and recovers a panic, then releases
// the slot (defer order matters). claimed is false for fed keys, which hold no
// slot and must not release another press's.
func (h *handlerState) runSequence(
	slot sequenceSlot,
	bindKey string,
	actions []string,
	claimed bool,
) {
	if claimed {
		defer h.endSequence(slot)
	}

	defer func() {
		if r := recover(); r != nil {
			h.logger.Error("Panic in hotkey handler",
				zap.Any("recover", r),
				zap.String("bind_key", bindKey))
		}
	}()

	h.executeActionSequence(bindKey, actions, nil)
}

// beginSequence claims a binding's slot and reports whether it got it. seqMu
// is a leaf below h.mu, so it's safe with or without h.mu held.
func (h *handlerState) beginSequence(slot sequenceSlot) bool {
	seqMu := &h.outer.seqMu

	seqMu.Lock()
	defer seqMu.Unlock()

	if h.seqInFlight == nil {
		h.seqInFlight = make(map[sequenceSlot]struct{})
	}

	if _, running := h.seqInFlight[slot]; running {
		return false
	}

	h.seqInFlight[slot] = struct{}{}

	return true
}

// endSequence releases the slot beginSequence claimed. Called with no other
// lock held.
func (h *handlerState) endSequence(slot sequenceSlot) {
	seqMu := &h.outer.seqMu

	seqMu.Lock()
	defer seqMu.Unlock()

	delete(h.seqInFlight, slot)
}

// maybeStartHeldRepeat starts a held repeat when enabled and actions are
// repeatable. bindKey and modeName come from handleHotkey. Caller must hold
// h.mu.
func (h *handlerState) maybeStartHeldRepeat(key, bindKey, modeName string, actions []string) {
	if h.heldRepeatingCancel != nil || h.motionApplies(actions) {
		return
	}

	if !h.config.HeldRepeat.Enabled || !isHeldRepeatAction(actions) {
		return
	}

	h.startHeldRepeat(key, bindKey, modeName, actions)
}

// startHeldRepeat runs the held action on a goroutine until key up. bindKey
// and modeName come from handleHotkey. Caller must hold h.mu.
func (h *handlerState) startHeldRepeat(key, bindKey, modeName string, actions []string) {
	cfg := h.config.HeldRepeat

	ctx, cancel := context.WithCancel(h.ctx)
	h.heldRepeatingKey = key
	h.heldRepeatingCancel = cancel

	// Same slot as the press, even if a sequence has since changed modes.
	slot := newSequenceSlot(modeName, bindKey)

	capturedActions := append([]string(nil), actions...)

	go func() {
		defer func() {
			if r := recover(); r != nil {
				h.logger.Error("Panic in held repeat handler",
					zap.Any("recover", r),
					zap.String("bind_key", bindKey))
			}
		}()

		heldrepeat.Run(ctx, cfg, capturedActions, func(tickActions []string) {
			h.dispatchRepeatedSequence(slot, bindKey, tickActions)
		})
	}()
}

// dispatchRepeatedSequence starts one repeat tick through the press's slot.
// Ticks during a slow sequence are dropped, so nothing runs after key up.
func (h *handlerState) dispatchRepeatedSequence(
	slot sequenceSlot,
	bindKey string,
	actions []string,
) {
	if !h.beginSequence(slot) {
		h.logger.Debug("Dropped a repeat of a binding still running",
			zap.String("bind_key", bindKey))

		return
	}

	go h.runSequence(slot, bindKey, append([]string(nil), actions...), true)
}

// isHeldRepeatAction reports whether actions is a single repeatable action
// (scroll, page, relative mouse move, cell move or snap).
func isHeldRepeatAction(actions []string) bool {
	return action.IsHeldRepeatAction(action.Name(config.HeldRepeatActionName(actions)))
}

// motionKeyOf returns the lowercase base key, as key up events carry it.
func motionKeyOf(key string) string {
	if i := strings.LastIndex(key, "+"); i >= 0 {
		key = key[i+1:]
	}

	return strings.ToLower(key)
}

// motionApplies reports whether a held binding glides (no repeat).
// Caller must hold h.mu.
func (h *handlerState) motionApplies(actions []string) bool {
	if h.motion == nil {
		return false
	}

	_, _, ok := h.config.HeldRepeat.HeldMotion(actions)

	return ok
}

// startMotion adds key to the glide's held set if its binding glides, and
// reports whether it did. Caller must hold h.mu.
func (h *handlerState) startMotion(key string, actions []string) bool {
	if h.motion == nil || h.fedPress {
		return false
	}

	dir, step, ok := h.config.HeldRepeat.HeldMotion(actions)
	if !ok {
		return false
	}

	// The IPC path would clear the selection so a click goes to the cursor.
	// The glide skips that path, so clear it here.
	if tracker, ok := activeModeExtension[selectionTracker](h); ok {
		tracker.ClearSelectionPoint()
	}

	h.motion.Press(motionKeyOf(key), dir, step)

	return true
}
