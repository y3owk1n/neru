package modes

import (
	"image"
	"strings"
	"unicode/utf8"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/components"
	componentbisect "github.com/y3owk1n/neru/v2/internal/app/components/bisect"
	configpkg "github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/bisect"
	"github.com/y3owk1n/neru/v2/internal/domain/geometry"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// startBisect activates bisect mode. The region starts as the configured
// capture area, or --capture-scope's. The cursor goes to its center and the
// frame replaces the previous mode's drawing.
func (h *handlerState) startBisect(activation modecmd.Activation) {
	isRefresh := h.appState.CurrentMode() == domain.ModeBisect

	_, activated := h.activateModeBase(
		domain.ModeNameBisect,
		h.config.Bisect.Enabled,
		action.TypeMoveMouse,
		"",
	)
	if !activated {
		if isRefresh {
			h.exitMode()
		}

		return
	}

	if isRefresh {
		h.stopIndicatorPolling()
	} else {
		// Keep the keyboard across the switch. See exitModeForTransition.
		defer h.exitModeForTransition()()
	}

	screen := h.bisectScreen()
	h.setScreenBounds(screen)

	scope := h.resolveCaptureScope(domain.ModeNameBisect, activation, &h.config.Bisect)

	var cursorShouldFollow bool
	if isRefresh && activation.CursorFollowSelection == nil && h.bisect != nil &&
		h.bisect.Context != nil {
		cursorShouldFollow = h.bisect.Context.CursorFollowSelection()
	} else {
		cursorShouldFollow = resolveCursorFollowSelection(activation.CursorFollowSelection)
	}

	// The start region is global. The overlay draws screen local.
	h.initializeBisectRegion(h.captureStart(domain.ModeNameBisect, screen, scope).Sub(screen.Min))
	h.bisect.Context.SetCursorFollowSelection(cursorShouldFollow)
	h.bisect.Context.SetCaptureScope(scope)

	// Enter before building the frame so quadrant labels use bisect's keymap.
	if !isRefresh {
		h.enterMode(domain.ModeBisect)
	}

	// One draw at activation, with no redraw for the cursor move.
	center := h.markBisectSelection()
	h.showFrame(h.bisectFrame(), "show bisect overlay")
	h.placeBisectCursor(center, "Failed to move cursor to the bisect region center")

	h.logger.Info("Bisect mode activated", zap.String("scope", scope))

	h.startIndicatorPolling(domain.ModeBisect)
}

// bisectScreen returns the active screen, or the held bounds if the platform
// can't say.
func (h *handlerState) bisectScreen() image.Rectangle {
	if h.system == nil {
		return h.screenBounds
	}

	bounds, err := h.system.ScreenBounds(h.ctx)
	if err != nil {
		if !derrors.IsNotSupported(err) {
			h.logger.Warn("Failed to get screen bounds for bisect", zap.Error(err))
		}

		return h.screenBounds
	}

	return bounds
}

// initializeBisectRegion builds a fresh session over start, in screen local
// coordinates.
func (h *handlerState) initializeBisectRegion(start image.Rectangle) {
	if h.bisect == nil {
		h.bisect = &components.BisectComponent{Context: &componentbisect.Context{}}
	}

	h.bisect.Region = bisect.NewRegion(start)
}

// bisectCut applies cut count times as one press and moves the cursor to the
// center of what remains.
func (h *handlerState) bisectCut(cut bisect.Cut, count int) {
	if h.bisect == nil || h.bisect.Region == nil {
		h.logger.Debug("Bisect region is nil, ignoring key press")

		return
	}

	if !h.bisect.Region.ApplyTimes(cut, count) {
		h.logger.Debug("Bisect cut changed nothing",
			zap.String("cut", cut.String()),
			zap.Int("count", count))

		return
	}

	h.logger.Debug("Bisect cut",
		zap.String("cut", cut.String()),
		zap.Int("count", count),
		zap.Int("depth", h.bisect.Region.Depth()))

	h.settleBisect("Failed to move cursor after bisect cut")
}

// settleBisect records the region's center as the selection, redraws, and
// moves the real or virtual pointer onto the center.
func (h *handlerState) settleBisect(moveFailureMessage string) {
	if h.bisect == nil || h.bisect.Region == nil {
		return
	}

	center := h.markBisectSelection()
	h.updateBisectOverlay()
	h.placeBisectCursor(center, moveFailureMessage)
}

// markBisectSelection records the region's center as the selection and
// returns it in global coordinates.
func (h *handlerState) markBisectSelection() image.Point {
	center := geometry.ConvertToAbsoluteCoordinates(h.bisect.Region.Center(), h.screenBounds)

	if h.bisect.Context != nil {
		h.bisect.Context.SetSelectionPoint(center)
	}

	return center
}

// placeBisectCursor moves the real cursor onto center when it follows the
// selection. Otherwise the frame's virtual pointer marks it.
func (h *handlerState) placeBisectCursor(center image.Point, moveFailureMessage string) {
	if h.bisect.Context != nil && !h.bisect.Context.CursorFollowSelection() {
		return
	}

	err := h.actionService.MoveCursorToPoint(h.ctx, center)
	if err != nil {
		h.logger.Error(moveFailureMessage, zap.Error(err))
	}
}

// updateBisectOverlay redraws the region on the overlay it is already on.
func (h *handlerState) updateBisectOverlay() {
	if h.bisect == nil || h.bisect.Region == nil {
		return
	}

	h.redrawFrame(h.bisectFrame(), "update bisect overlay")
}

// bisectFrame returns the region split in four, each quadrant labeled with
// its key.
func (h *handlerState) bisectFrame() ports.BisectFrame {
	if h.bisect == nil || h.bisect.Region == nil {
		return ports.BisectFrame{}
	}

	return ports.BisectFrame{
		Bounds:  h.bisect.Region.Bounds(),
		Depth:   h.bisect.Region.Depth(),
		Keys:    bisectQuadrantKeys(h.settledKeymap().Bindings()),
		Pointer: h.bisectPointer(),
	}
}

// bisectQuadrantKeys returns the key bound to each quadrant cut, in reading
// order, from the bindings in force. Unbound is a space. With several keys
// the alphabetically first wins.
func bisectQuadrantKeys(bindings []configpkg.Binding) string {
	quadrants := [4]bisect.Cut{
		bisect.CutUpLeft,
		bisect.CutUpRight,
		bisect.CutDownLeft,
		bisect.CutDownRight,
	}
	labels := [4]string{" ", " ", " ", " "}

	for _, binding := range bindings {
		// A cell shows one character, so skip named keys.
		if len(binding.Steps) != 1 || utf8.RuneCountInString(binding.Key) != 1 {
			continue
		}

		key := binding.Key

		cut, ok := bisectCutOfBinding(binding.Steps[0])
		if !ok {
			continue
		}

		for index, quadrant := range quadrants {
			if cut == quadrant && (labels[index] == " " || key < labels[index]) {
				labels[index] = key
			}
		}
	}

	return strings.Join(labels[:], "")
}

// bisectCutOfBinding parses the cut from "action bisect --direction=<cut>"
// or "action bisect --direction <cut>".
func bisectCutOfBinding(step string) (bisect.Cut, bool) {
	fields := strings.Fields(step)

	const prefixLen = 2 // "action bisect"
	if len(fields) < prefixLen+1 || fields[0] != "action" ||
		fields[1] != string(action.NameBisect) {
		return 0, false
	}

	for index := prefixLen; index < len(fields); index++ {
		value, joined := strings.CutPrefix(fields[index], "--direction=")
		if !joined {
			if fields[index] != "--direction" || index+1 >= len(fields) {
				continue
			}

			value = fields[index+1]
		}

		cut, err := bisect.ParseCut(value)
		if err != nil {
			return 0, false
		}

		return cut, true
	}

	return 0, false
}

// refreshBisectForMonitorMove remaps the region onto the target screen and
// shows it there.
func (h *handlerState) refreshBisectForMonitorMove(targetBounds image.Rectangle) {
	h.setScreenBounds(targetBounds)
	h.remapBisect(geometry.NormalizeToLocalCoordinates(targetBounds))
	h.showFrame(h.bisectFrame(), "refresh bisect after monitor move")
}

// refreshBisectForScreenChange remaps the region onto the changed display.
// Caller holds h.mu (ADR 0004).
func (h *handlerState) refreshBisectForScreenChange() {
	h.setScreenBounds(h.bisectScreen())
	h.remapBisect(geometry.NormalizeToLocalCoordinates(h.screenBounds))

	if h.bisect != nil && h.bisect.Region != nil {
		h.showFrame(h.bisectFrame(), "refresh bisect after screen change")
	}
}

// remapBisect scales the region and its history onto new screen local
// bounds and drops the selection. With no region it starts fresh.
func (h *handlerState) remapBisect(normalizedBounds image.Rectangle) {
	if h.bisect != nil && h.bisect.Region != nil {
		h.bisect.Region.RemapToNewBounds(normalizedBounds)
	} else {
		h.initializeBisectRegion(normalizedBounds)
	}

	if h.bisect != nil && h.bisect.Context != nil {
		h.bisect.Context.ClearSelectionPoint()
	}
}

// cleanupBisectMode handles cleanup for bisect mode.
func (h *handlerState) cleanupBisectMode() {
	if h.bisect != nil {
		if h.bisect.Context != nil {
			h.bisect.Context.Reset()
		}

		h.bisect.Region = nil

		// Drop the virtual pointer before the frame clears.
		h.updateGridPointer(domain.ModeBisect, ports.GridPointer{})
	}

	// Stop the poller before the frame clears, or a late tick redraws it.
	h.stopIndicatorPolling()
	h.stopHeldRepeat()
}
