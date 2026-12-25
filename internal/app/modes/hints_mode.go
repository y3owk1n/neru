package modes

import (
	"context"
	"image"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// Mode, then each optional extension hints implements (extensions.go).
var (
	_ Mode                   = (*HintsMode)(nil)
	_ cursorFollowSelector   = (*HintsMode)(nil)
	_ exitStepReporter       = (*HintsMode)(nil)
	_ inputEditor            = (*HintsMode)(nil)
	_ hotkeyOverrideReporter = (*HintsMode)(nil)
	_ themeRefresher         = (*HintsMode)(nil)
	_ screenRefresher        = (*HintsMode)(nil)
	_ strategyReporter       = (*HintsMode)(nil)
	_ captureScopeReporter   = (*HintsMode)(nil)
)

// HintsMode implements the Mode interface for hints-based navigation.
type HintsMode struct {
	baseMode
}

// NewHintsMode creates a new hints mode implementation.
func NewHintsMode(handler *handlerState) *HintsMode {
	return &HintsMode{
		baseMode: newBaseMode(handler, "HintsMode"),
	}
}

// Activate enters hints mode with the activation's flags.
func (m *HintsMode) Activate(activation modecmd.Activation) {
	m.handler.activateHintModeWithAction(activation)
}

// HandleKey processes a key press within hints mode.
func (m *HintsMode) HandleKey(key string) {
	m.handler.handleHintsModeKey(key)
}

// RefreshForMonitorMove rescans hints on the display the cursor landed on,
// keeping the session's filters. Nothing to label exits the mode.
func (m *HintsMode) RefreshForMonitorMove(ctx context.Context, targetBounds image.Rectangle) {
	m.handler.refreshHintsForMonitorMove(ctx, targetBounds)
}

// RefreshForThemeChange redraws the current labels in the new colors without
// rescanning. An open search box is redrawn too, since some backends paint it
// on the same surface and would otherwise drop it.
func (m *HintsMode) RefreshForThemeChange() bool {
	handler := m.handler

	if handler.hints == nil || handler.hints.Context == nil {
		return false
	}

	hintCollection := handler.hints.Context.Hints()
	if hintCollection == nil {
		return false
	}

	handler.redrawFrame(
		ports.HintsFrame{
			Screen: handler.screenBounds,
			Hints:  hintCollection.All(),
		},
		"refresh hints after theme change",
	)

	if handler.hints.Context.SearchActive() {
		handler.drawHintSearchInput()
	}

	return true
}

// RefreshForScreenChange rescans hints on the changed display with the
// session's filters. Nothing to label exits the mode. Returns false only when
// hints are disabled, so the caller resizes the overlay.
func (m *HintsMode) RefreshForScreenChange(ctx context.Context) bool {
	handler := m.handler

	if handler.config == nil || !handler.config.Hints.Enabled {
		return false
	}

	if handler.refreshHintsForScreenChange(ctx) {
		handler.logger.Debug("Hint overlay resized and regenerated for new screen bounds")
	} else {
		handler.logger.Debug("Hints left the mode during the screen-change refresh")
	}

	return true
}

// Exit tears hints mode down.
func (m *HintsMode) Exit() {
	m.handler.cleanupHintsMode()
}

// CursorFollowSelection reports whether the hint session moves the real cursor
// onto the hints it selects.
func (m *HintsMode) CursorFollowSelection() (bool, bool) {
	modeContext, ok := m.cursorFollowContext()
	if !ok {
		return false, false
	}

	return modeContext.CursorFollowSelection(), true
}

// ApplyCursorFollowSelection sets or toggles the preference. It only affects
// later selections, since hints has no virtual pointer or selection point.
func (m *HintsMode) ApplyCursorFollowSelection(desired *bool) (bool, bool) {
	modeContext, ok := m.cursorFollowContext()
	if !ok {
		return false, false
	}

	return applyCursorFollow(modeContext, desired), true
}

// ExitSteps reports the --on-exit steps this hint session was activated with.
func (m *HintsMode) ExitSteps() []string {
	if m.handler.hints == nil || m.handler.hints.Context == nil {
		return nil
	}

	return m.handler.hints.Context.OnExit()
}

// ResetInput is a deliberate no-op. Hints has no input to clear short of
// re-entering the mode.
func (m *HintsMode) ResetInput() {}

// Backspace takes back the last typed character of the hint label being
// entered, and forgets where a cycle_hint walk had got to.
func (m *HintsMode) Backspace() {
	handler := m.handler

	// During a --repeat copy the typed keys are held, not in the manager.
	if handler.holdingLabelKeys() {
		if count := len(handler.heldLabelKeys); count > 0 {
			handler.heldLabelKeys = handler.heldLabelKeys[:count-1]
		}

		return
	}

	if handler.hints != nil && handler.hints.Context != nil &&
		handler.hints.Context.Manager() != nil {
		backspaceErr := handler.hints.Context.Manager().HandleBackspace()
		if backspaceErr != nil {
			handler.logger.Error("Hint backspace failed", zap.Error(backspaceErr))
		}
	}

	handler.cycleHintIndex = -1

	// An emptied label ends typing, so a held scan can run.
	handler.resumeAutoRefreshIfIdle()
}

// HasAppHotkeyOverrides reports whether [[hints.app_configs]] binds any per-app
// hotkey or select_with entry.
func (m *HintsMode) HasAppHotkeyOverrides() bool {
	if m.handler.config == nil {
		return false
	}

	return m.handler.config.Hints.HasAppHotkeyOverrides() ||
		m.handler.config.Hints.HasAppSelectWithOverrides()
}

// ActiveStrategy reports the strategy the open hint session scanned with.
func (m *HintsMode) ActiveStrategy() string {
	if m.handler.hints == nil || m.handler.hints.Context == nil {
		return ""
	}

	return m.handler.hints.Context.ActiveStrategy()
}

// ActiveCaptureScope reports the scope the open hint session scanned.
func (m *HintsMode) ActiveCaptureScope() string {
	if m.handler.hints == nil || m.handler.hints.Context == nil {
		return ""
	}

	return m.handler.hints.Context.ActiveCaptureScope()
}

// cursorFollowContext is the hint session's preference carrier, or false when
// there is no session.
func (m *HintsMode) cursorFollowContext() (cursorFollowContext, bool) {
	if m.handler.hints == nil || m.handler.hints.Context == nil {
		return nil, false
	}

	return m.handler.hints.Context, true
}
