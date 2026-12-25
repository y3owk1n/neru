package modes

import (
	"context"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// showFrame sizes, shows, switches and draws the overlay for frame in one
// call. It reports whether the frame reached the screen. CodeNotSupported
// counts as not reached. With no port (tests) it reports true. Grid abandons
// its activation on false.
//
// Caller must hold h.mu (see this package's AGENTS.md).
func (h *handlerState) showFrame(frame ports.Frame, operation string) bool {
	if h.overlayPort == nil {
		return true
	}

	return h.showFrameResult(frame, operation) == nil
}

// showFrameResult is showFrame returning the error, so monitor select can
// tell an unsupported surface from a failed draw and notify the user. A
// missing port is CodeNotSupported here.
func (h *handlerState) showFrameResult(frame ports.Frame, operation string) error {
	if h.overlayPort == nil {
		return derrors.New(derrors.CodeNotSupported, "no overlay to draw on")
	}

	err := h.overlayPort.ShowFrame(h.ctx, frame)
	h.reportFrameError(err, operation)

	return err
}

// redrawFrame draws a Frame on an overlay already up. Failures are only
// logged, under operation.
func (h *handlerState) redrawFrame(frame ports.Frame, operation string) {
	if h.overlayPort == nil {
		return
	}

	h.reportFrameError(h.overlayPort.RedrawFrame(h.ctx, frame), operation)
}

// clearOverlayFrame clears the screen and returns the overlay to idle. It
// also resets hintsFrameOnScreen so the next hints activation shows the
// window again.
func (h *handlerState) clearOverlayFrame() {
	h.hintsFrameOnScreen = false

	h.clearOverlayFrameForRedraw()
}

// clearOverlayFrameForRedraw clears the frame for a mode that will redraw it,
// such as a monitor move before the cursor warps. It leaves
// hintsFrameOnScreen alone since the redraw resets it before SetHints.
//
// It uses a background context since it also runs during cleanup, after h.ctx
// is canceled. Shows keep h.ctx so nothing draws after cancel.
func (h *handlerState) clearOverlayFrameForRedraw() {
	if h.overlayPort == nil {
		return
	}

	clearErr := h.overlayPort.ClearFrame(context.Background())
	if clearErr != nil {
		h.logger.Error("Failed to clear overlay", zap.Error(clearErr))
	}
}

// updateGridMatches narrows the grid on screen to the typed prefix.
//
// This and the three below are per keystroke grid updates kept as plain port
// calls for latency (ADR 0003).
func (h *handlerState) updateGridMatches(prefix string) {
	if h.overlayPort == nil {
		return
	}

	h.overlayPort.UpdateGridMatches(prefix)
}

// setGridHideUnmatched says whether cells that no longer match disappear.
func (h *handlerState) setGridHideUnmatched(hide bool) {
	if h.overlayPort == nil {
		return
	}

	h.overlayPort.SetGridHideUnmatched(hide)
}

// showGridSubgrid opens the subgrid inside cell with its virtual pointer. One
// call for both saves a repaint per keystroke (#1492).
func (h *handlerState) showGridSubgrid(cell *domainGrid.Cell, pointer ports.GridPointer) {
	if h.overlayPort == nil {
		return
	}

	h.overlayPort.ShowGridSubgrid(cell, pointer)
}

// updateGridPointer moves or hides the virtual pointer on a grid surface.
func (h *handlerState) updateGridPointer(mode domain.Mode, pointer ports.GridPointer) {
	if h.overlayPort == nil {
		return
	}

	h.overlayPort.UpdateGridPointer(mode, pointer)
}

// reportFrameError logs a frame failure. CodeNotSupported (no surface, or
// content it can't place, #1333) logs at debug.
func (h *handlerState) reportFrameError(err error, operation string) {
	if err == nil {
		return
	}

	if derrors.IsNotSupported(err) {
		// Nothing is on screen. The overlay logs why.
		h.logger.Debug("Overlay frame not drawn",
			zap.String("operation", operation))

		return
	}

	h.logger.Error("Overlay frame failed",
		zap.String("operation", operation),
		zap.Error(err))
}
