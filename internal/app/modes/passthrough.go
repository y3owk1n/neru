package modes

import (
	"slices"
	"strings"
	"time"

	"go.uber.org/zap"

	configpkg "github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
)

// passthroughHintRefreshDelay gives the OS time to act on a passed through
// shortcut (e.g. Cmd+Tab) before hints re-collect elements.
const passthroughHintRefreshDelay = 300 * time.Millisecond

// syncModifierPassthrough tells the event tap which keys the active mode
// binds. The tap consumes those and passes the rest through. Callers pass the
// active mode, and each one runs where the keymap is rebuilt.
//
// Caller must hold h.mu.
func (h *handlerState) syncModifierPassthrough(mode domain.Mode) {
	if !h.hasEventTap() {
		return
	}

	enabled := h.passthroughEnabledFor(mode)

	h.setPassthroughCallback(h.passthroughCallbackFor(mode, enabled))

	// Keymaps only matter with passthrough on. Off, the tap consumes everything.
	keymap := configpkg.Keymap{}
	globalHotkeys := configpkg.Keymap{}
	blacklist := []string(nil)
	selectWithChords := []string(nil)

	if enabled {
		keymap, globalHotkeys = h.settledKeymaps()

		// The macOS tap matches entries by spelling, so aliases go in canonical.
		for _, key := range h.config.General.PassthroughUnboundedKeysBlacklist {
			blacklist = append(blacklist, keyvocab.CanonicalHotkeyForPlatform(key))
		}

		// Blacklist the mode's keys and the global chords it falls back to, so
		// the tap consumes them and the app never gets the user's hotkey.
		for _, key := range append(keymap.Keys(), globalHotkeys.Keys()...) {
			blacklist = append(blacklist, keyvocab.CanonicalHotkeyForPlatform(key))
		}

		// A hint character held with a select_with modifier is label input.
		selectWithChords = append(h.selectWithChords(), h.vimChords()...)
		for _, chord := range selectWithChords {
			blacklist = append(blacklist, keyvocab.CanonicalHotkeyForPlatform(chord))
		}
	}

	h.setModifierPassthrough(enabled, blacklist)

	h.setInterceptedModifierKeys(modeModifierKeys(keymap, globalHotkeys, selectWithChords...))
}

// passthroughEnabledFor reports whether the event tap should hand unbound
// modifier chords to the focused app while mode is active. Idle counts as off.
//
// Caller must hold h.mu.
func (h *handlerState) passthroughEnabledFor(mode domain.Mode) bool {
	return h.config != nil &&
		mode != domain.ModeIdle &&
		h.config.General.PassthroughUnboundedKeys
}

// RefreshPassthroughForFocusedAppChange re-syncs the event tap with the
// bindings of the app the user just switched to, while a mode stays open.
//
// Passthrough has to be pushed on a focus change, since the blacklist decides
// whether Neru sees the next chord at all (ADR 0005). Call it from a
// goroutine (`handleAppActivation`, `app/lifecycle.go`), never from the macOS
// main queue. It reads the published app, so racing calls are harmless, and
// returns if nothing is published.
func (h *Handler) RefreshPassthroughForFocusedAppChange() {
	h.mu.Lock()
	defer h.mu.Unlock()

	mode := h.appState.CurrentMode()

	// Act only if an app was published, passthrough is on, and the focused app
	// can change what the mode binds.
	if _, published := h.focusedApp.published(); !published {
		return
	}

	// Checks both tables, since [[app_configs]] can rebind a global chord too.
	if !h.passthroughEnabledFor(mode) || !h.focusedAppCanChangeWhatIsBound(mode) {
		return
	}

	h.syncModifierPassthrough(mode)
}

func (h *handlerState) passthroughCallbackFor(mode domain.Mode, enabled bool) func() {
	if !enabled {
		return nil
	}

	session := h.modeSession

	return func() {
		h.outer.handlePassthrough(mode, session)
	}
}

const initialCapacity = 16

// modeModifierKeys returns the modifier chords in mode, global and input,
// canonicalized, deduplicated and sorted. The event tap intercepts these.
func modeModifierKeys(mode, global configpkg.Keymap, input ...string) []string {
	keys := make([]string, 0, initialCapacity)
	seen := make(map[string]struct{}, initialCapacity)

	for _, chords := range [][]string{mode.Keys(), global.Keys(), input} {
		for _, key := range chords {
			trimmed := strings.TrimSpace(key)
			if trimmed == "" || !keyvocab.HasPassthroughModifier(trimmed) {
				continue
			}

			normalized := keyvocab.CanonicalHotkeyForPlatform(trimmed)
			if _, exists := seen[normalized]; exists {
				continue
			}

			seen[normalized] = struct{}{}

			keys = append(keys, normalized)
		}
	}

	if len(keys) == 0 {
		return nil
	}

	slices.Sort(keys)

	return keys
}

// handlePassthrough runs after a modifier shortcut was passed through while a
// mode was active. mode and session let a late callback skip a newer
// activation.
func (h *Handler) handlePassthrough(mode domain.Mode, session uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.passthroughTick(mode, session)
}

// passthroughTick is the locked body of handlePassthrough. Only hints refresh,
// since their elements may have moved (e.g. Cmd+Tab). Other modes use screen
// coordinates.
//
// Caller must hold h.mu.
func (h *handlerState) passthroughTick(mode domain.Mode, session uint64) {
	if h.modeSession != session || h.appState.CurrentMode() != mode {
		return
	}

	h.cancelPendingModifierToggle()

	if h.config != nil && h.config.General.ShouldExitAfterPassthrough {
		h.logger.Debug("Exiting mode after passthrough",
			zap.String("mode", domain.ModeString(mode)),
			zap.Uint64("session", session))
		h.exitMode()

		return
	}

	if mode != domain.ModeHints {
		return
	}

	h.logger.Debug("Scheduling hint refresh after modifier passthrough")

	// Cancel any existing refresh timer to debounce rapid passthroughs.
	if h.refreshHintsTimer != nil {
		h.refreshHintsTimer.Stop()
	}

	var timer *time.Timer

	timerSession := h.modeSession

	timer = time.AfterFunc(passthroughHintRefreshDelay, func() {
		h.outer.mu.Lock()
		defer h.outer.mu.Unlock()

		// Skip if hints exited or was re-entered while waiting.
		if h.modeSession != timerSession || h.appState.CurrentMode() != domain.ModeHints {
			return
		}

		// Clear the reference only if this is still the active timer.
		if h.refreshHintsTimer == timer {
			h.refreshHintsTimer = nil
		}

		h.logger.Debug("Refreshing hints after modifier passthrough",
			zap.Duration("delay", passthroughHintRefreshDelay))
		h.refreshHintSession()
	})
	h.refreshHintsTimer = timer
}
