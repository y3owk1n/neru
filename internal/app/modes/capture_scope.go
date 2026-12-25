package modes

import (
	"context"
	"image"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
)

// captureScopeBundleTimeout bounds the focused app lookup for a per-app
// scope, so a slow AX answer can't stall activation.
const captureScopeBundleTimeout = time.Second

// captureScoped is a config section with a capture scope and per-app
// overrides (bisect, grid, recursive grid).
type captureScoped interface {
	HasAppCaptureScopeOverrides() bool
	CaptureScopeForApp(bundleID string) string
}

// resolveCaptureScope returns the scope a session starts from. Precedence is
// --capture-scope, then the focused app's app_configs entry, then the section.
// A failed app lookup falls back to the section. mode is for the log.
func (h *handlerState) resolveCaptureScope(
	mode string,
	activation modecmd.Activation,
	section captureScoped,
) string {
	if activation.CaptureScope != nil {
		return *activation.CaptureScope
	}

	if !section.HasAppCaptureScopeOverrides() {
		return section.CaptureScopeForApp("")
	}

	bundleCtx, bundleCancel := context.WithTimeout(h.ctx, captureScopeBundleTimeout)
	bundleID, bundleIDErr := h.actionService.FocusedAppBundleID(bundleCtx)

	bundleCancel()

	if bundleIDErr != nil {
		h.logger.Debug("Failed to get the focused app for the capture scope",
			zap.String("mode", mode), zap.Error(bundleIDErr))

		return section.CaptureScopeForApp("")
	}

	return section.CaptureScopeForApp(bundleID)
}

// captureStart returns the starting region in global coordinates. That is
// the focused window, clipped to screen, when the scope is window and one is
// focused. Otherwise the screen. mode is for the log.
func (h *handlerState) captureStart(
	mode string,
	screen image.Rectangle,
	scope string,
) image.Rectangle {
	if scope != domain.CaptureScopeWindow || h.system == nil {
		return screen
	}

	window, focused, err := h.system.FocusedWindowBounds(h.ctx)
	if err != nil {
		// Warn even on CodeNotSupported. The user asked for a window.
		h.logger.Warn("Failed to get the focused window; using the screen",
			zap.String("mode", mode), zap.Error(err))

		return screen
	}

	if !focused || window.Empty() {
		h.logger.Debug("No focused window; using the screen", zap.String("mode", mode))

		return screen
	}

	clipped := window.Intersect(screen)
	if clipped.Empty() {
		return screen
	}

	return clipped
}
