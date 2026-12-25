package modes

import (
	"context"
	"image"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// Mode, then the optional extensions a declared mode implements
// (extensions.go).
var (
	_ Mode                   = (*CustomMode)(nil)
	_ hotkeyOverrideReporter = (*CustomMode)(nil)
)

// CustomMode implements Mode for every mode declared under [modes.<name>].
// The name on the handler picks the keymap, indicator label and frame.
//
// It is scroll mode without scrolling. It draws nothing, captures the keyboard,
// runs keys from the settled keymap, and shows the declared indicator label.
type CustomMode struct {
	baseMode
}

// NewCustomMode creates the mode every declared mode runs on.
func NewCustomMode(handler *handlerState) *CustomMode {
	return &CustomMode{
		baseMode: newBaseMode(handler, "CustomMode"),
	}
}

// Activate enters the declared mode the activation names. The handler deals
// with --toggle first. The name is checked here too, since internal callers
// skip the IPC grammar.
func (m *CustomMode) Activate(activation modecmd.Activation) {
	m.handler.startCustomMode(activation.Name)
}

// HandleKey does nothing. The mode's hotkey table drives all its keys.
func (m *CustomMode) HandleKey(_ string) {}

// RefreshForMonitorMove switches the overlay back to the declared mode on the
// new display. On Linux the indicators show only while the shared surface
// does.
func (m *CustomMode) RefreshForMonitorMove(_ context.Context, _ image.Rectangle) {
	m.handler.showFrame(m.handler.customFrame(), "refresh custom mode after monitor move")
}

// Exit tears the declared mode down. The name is cleared when the app state
// leaves ModeCustom.
func (m *CustomMode) Exit() {
	// Stop the poller before common cleanup clears the frame, or a late tick
	// redraws an indicator.
	m.handler.stopIndicatorPolling()
	m.handler.stopHeldRepeat()

	if m.handler.cursorState != nil {
		m.handler.cursorState.Reset()
	}
}

// HasAppHotkeyOverrides reports whether the declared mode's [[app_configs]]
// binds any per-app hotkey. If not, the keymap settles without a focus query.
func (m *CustomMode) HasAppHotkeyOverrides() bool {
	if m.handler.config == nil {
		return false
	}

	return m.handler.config.Modes[m.handler.appState.CustomModeName()].HasAppHotkeyOverrides()
}

// startCustomMode enters the declared mode called name. The name is set
// first because entering settles the keymap by name. Caller must hold h.mu.
func (h *handlerState) startCustomMode(name string) {
	if h.config == nil {
		return
	}

	if _, declared := h.config.Modes[name]; !declared {
		h.logger.Warn("Custom mode activation refused: mode is not declared",
			zap.String("mode", name))

		return
	}

	h.prepareForModeActivation()

	if h.appState.CurrentMode() != domain.ModeIdle {
		h.cleanupForKeymapModeTransition()
	}

	h.appState.SetCustomModeName(name)

	h.enterMode(domain.ModeCustom)

	// The frame replaces the previous mode's drawing and tells the overlay
	// which mode the indicators name.
	h.showFrame(h.customFrame(), "show custom mode overlay")
	h.startIndicatorPolling(domain.ModeCustom)

	h.logger.Info("Custom mode activated", zap.String("mode", name))
}

// customFrame returns the current declared mode's frame. Caller must hold
// h.mu.
func (h *handlerState) customFrame() ports.CustomFrame {
	return ports.CustomFrame{Name: h.appState.CustomModeName()}
}

// DeclaresMode reports whether the config declares a mode called name, so
// callers can refuse "mode <name>" early.
func (h *Handler) DeclaresMode(name string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.config == nil {
		return false
	}

	_, declared := h.config.Modes[name]

	return declared
}
