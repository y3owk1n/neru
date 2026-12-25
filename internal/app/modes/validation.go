package modes

import (
	"context"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

const (
	// ValidationTimeout is the timeout for validation checks.
	ValidationTimeout = 2 * time.Second
	// cursorSyncTimeout is the timeout for cursor sync before mode activation.
	cursorSyncTimeout = 150 * time.Millisecond
)

// validateModeActivation returns an error if the mode can't be activated. A
// non-empty bundleID is used for the exclusion check, skipping the AX call.
func (h *handlerState) validateModeActivation(
	bundleID string,
	modeName string,
	modeEnabled bool,
) error {
	// macOS secure input blocks key events while a password field is focused.
	// Always false on other platforms.
	if h.system != nil && h.system.IsSecureInputEnabled() {
		h.system.ShowSecureInputNotification()

		return derrors.New(
			derrors.CodeSecureInputEnabled,
			"secure input is enabled, so a password field may be focused",
		)
	}

	if !h.appState.IsEnabled() {
		return derrors.New(derrors.CodeInvalidInput, "neru is disabled")
	}

	if !modeEnabled {
		return derrors.Newf(derrors.CodeInvalidInput, "mode %s is disabled", modeName)
	}

	if bundleID == "" {
		ctx, cancel := context.WithTimeout(h.ctx, ValidationTimeout)
		defer cancel()

		focused, focusedErr := h.actionService.FocusedAppBundleID(ctx)
		if focusedErr != nil {
			h.logger.Warn("Failed to check if app is excluded", zap.Error(focusedErr))
		}

		bundleID = focused
	}

	// Live config, so a reload of excluded_apps applies here too.
	if h.config != nil && h.config.IsAppExcluded(bundleID) {
		return derrors.New(derrors.CodeInvalidInput, "focused app is excluded")
	}

	return nil
}

// prepareForModeActivation resets scroll state and syncs the platform cursor
// cache before a mode activates.
func (h *handlerState) prepareForModeActivation() {
	h.resetScrollContext()
	h.syncCursorPositionForModeActivation()
}

// resetScrollContext resets the state scroll mode leaves behind.
func (h *handlerState) resetScrollContext() {
	if h.scroll.Context.IsActive() {
		h.scroll.Context.Reset()
		// Leaving scroll mode also clears its skip-restore flag.
		h.cursorState.Reset()
	}
}

// syncCursorPositionForModeActivation refreshes the adapter's cached cursor
// position, if the platform keeps one.
func (h *handlerState) syncCursorPositionForModeActivation() {
	h.syncCursorPosition(h.ctx)
}

// syncCursorPosition refreshes the platform's cursor cache within
// cursorSyncTimeout. Failure warns, since a stale cursor puts the overlay on
// the wrong display (#1279).
//
// Runs under h.mu (activation) or only moveMonitorMu (monitor moves). Touch
// only h.system and h.logger, which are set at construction. Reading h.config
// or a mode component here races with the unlocked caller.
func (h *handlerState) syncCursorPosition(ctx context.Context) {
	syncer, ok := h.system.(ports.CursorSynchronizer)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, cursorSyncTimeout)
	defer cancel()

	err := syncer.SyncCursorPosition(ctx)
	if err != nil {
		h.logger.Warn(
			"Failed to sync cursor position; monitor selection may be stale",
			zap.Error(err),
		)
	}
}
