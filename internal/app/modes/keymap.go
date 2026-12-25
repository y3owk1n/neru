package modes

// The keymap keys dispatch against, and the focused app it was built for. A
// keystroke reads the keymap and never asks the OS. Mode entry and config
// reloads rebuild it in place. After a focus change it's rebuilt on the next
// read, from what the watcher published. See ADR 0005.

import (
	"sync/atomic"

	"go.uber.org/zap"

	configpkg "github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
)

// focusedAppCell holds the focused app the app watcher last announced. It's
// written lock free and read under h.mu, since on macOS the watcher runs on
// the main queue, which must never take h.mu (internal/app/modes/AGENTS.md).
// It may lag, so callers needing the real focused app ask the accessibility
// service.
type focusedAppCell struct {
	// identifier is nil until the first publish, which never comes on a
	// platform without a focus watcher. An empty string is a real value, an
	// app the platform can't name, which matches no override.
	identifier atomic.Pointer[string]
}

// publish records the focused app without locking (see the type comment). A
// nil cell, built only in tests, ignores it.
func (c *focusedAppCell) publish(focusedApp string) {
	if c == nil {
		return
	}

	c.identifier.Store(&focusedApp)
}

// published returns the last published app, or false if none was.
func (c *focusedAppCell) published() (string, bool) {
	if c == nil {
		return "", false
	}

	focusedApp := c.identifier.Load()
	if focusedApp == nil {
		return "", false
	}

	return *focusedApp, true
}

// PublishFocusedApp records the app now receiving keystrokes, so the keymap
// can be rebuilt without asking the platform. It must not lock, since the watcher
// calls it on the macOS main queue (internal/app/modes/AGENTS.md, "What runs
// under h.mu"). Don't make it a locked setter.
func (h *Handler) PublishFocusedApp(focusedApp string) {
	h.focusedApp.publish(focusedApp)
}

// keymapInputs is everything the settled keymap depends on. It's comparable,
// so checking for a change is one equality.
type keymapInputs struct {
	mode domain.Mode
	// name is the declared mode's name for ModeCustom, else empty.
	name   string
	config *configpkg.Config
	// focusedApp is the app whose overrides apply. mustAsk means nothing
	// published it, so settling asks the platform. Both stay zero when no
	// per-app override applies. While nothing publishes the inputs stay equal,
	// so a keystroke never asks again (resolveFocusedApp).
	focusedApp string
	mustAsk    bool
}

// keymapModeName is the config table name: the built-in mode's name or the
// declared one.
func (inputs keymapInputs) keymapModeName() string {
	if inputs.mode == domain.ModeCustom {
		return inputs.name
	}

	return domain.ModeString(inputs.mode)
}

// settledKeymap returns the active mode's bindings, settling them first if
// needed. Read this, don't merge a copy. Caller must hold h.mu.
func (h *handlerState) settledKeymap() configpkg.Keymap {
	h.settleKeymaps()

	return h.keymap
}

// settledKeymaps returns the mode's table, then the global fallback chords,
// settling once for both so a keystroke pays for one keymapInputs. Caller must
// hold h.mu.
func (h *handlerState) settledKeymaps() (configpkg.Keymap, configpkg.Keymap) {
	h.settleKeymaps()

	return h.keymap, h.globalHotkeys
}

// settleKeymaps rebuilds both tables if their inputs changed, resolving the
// focused app at most once (ADR 0005). Caller must hold h.mu.
func (h *handlerState) settleKeymaps() {
	inputs := h.keymapInputs()
	if h.keymapSettled && h.keymapSettledFor == inputs {
		return
	}

	h.keymap = configpkg.Keymap{}
	h.globalHotkeys = configpkg.Keymap{}
	h.selectWith = configpkg.SelectWith{}

	if inputs.config != nil {
		focusedApp := h.resolveFocusedApp(inputs)

		h.keymap = inputs.config.ResolveKeymap(inputs.keymapModeName(), focusedApp)

		if inputs.mode == domain.ModeHints {
			h.selectWith = inputs.config.ResolveSelectWith(focusedApp)
		}

		// No fallback in idle. The platform's hotkeys run global bindings
		// there, and a fed key must not fire one.
		if inputs.mode != domain.ModeIdle {
			h.globalHotkeys = inputs.config.ResolveGlobalKeymap(focusedApp).ModeFallback()
		}
	}

	h.keymapSettledFor = inputs
	h.keymapSettled = true

	h.logger.Debug("Keymap settled",
		zap.String("mode", domain.ModeString(inputs.mode)),
		zap.Int("binding_count", h.keymap.Len()),
		zap.Int("global_fallback_count", h.globalHotkeys.Len()),
		zap.Int("select_with_count", h.selectWith.Len()),
		zap.Bool("asked_the_platform", inputs.mustAsk))
}

// keymapInputs reads what the keymap depends on without asking the platform,
// so it's cheap per keystroke. Caller must hold h.mu.
func (h *handlerState) keymapInputs() keymapInputs {
	inputs := keymapInputs{
		mode:   h.appState.CurrentMode(),
		name:   h.appState.CustomModeName(),
		config: h.config,
	}

	if !h.focusedAppCanChangeWhatIsBound(inputs.mode) {
		// No override can apply, so the focused app doesn't matter.
		return inputs
	}

	focusedApp, published := h.focusedApp.published()
	inputs.focusedApp = focusedApp
	inputs.mustAsk = !published

	return inputs
}

// focusedAppCanChangeWhatIsBound reports whether the mode's table, or outside
// idle the global fallback, has per-app overrides. Caller must hold h.mu.
func (h *handlerState) focusedAppCanChangeWhatIsBound(mode domain.Mode) bool {
	if h.activeModeHasAppHotkeyOverrides() {
		return true
	}

	return mode != domain.ModeIdle &&
		h.config != nil &&
		h.config.HasGlobalAppHotkeyOverrides()
}

// resolveFocusedApp returns the published focused app, or asks the platform if
// none was published. Asking only happens on mode entry or config reload,
// never on a keystroke. Without a watcher (some Linux compositors) it asks once
// per mode opened. Caller must hold h.mu.
func (h *handlerState) resolveFocusedApp(inputs keymapInputs) string {
	if !inputs.mustAsk {
		return inputs.focusedApp
	}

	if h.actionService == nil {
		return ""
	}

	focusedApp, err := h.actionService.FocusedAppBundleID(h.ctx)
	if err != nil {
		h.logger.Debug("Failed to get the focused app for the keymap", zap.Error(err))

		return ""
	}

	return focusedApp
}
