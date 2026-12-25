package modes

import (
	"context"
	"image"
	"time"

	"github.com/y3owk1n/neru/v2/internal/app/services/stickyindicator"
	"github.com/y3owk1n/neru/v2/internal/domain"
)

const (
	indicatorPollInterval = 16 * time.Millisecond
	indicatorPollTimeout  = 100 * time.Millisecond
)

// startIndicatorPolling starts the goroutine that follows the cursor with the
// mode, sticky modifier and virtual pointer indicators. Caller holds h.mu.
func (h *handlerState) startIndicatorPolling(mode domain.Mode) {
	if h.indicatorTicker != nil || h.indicatorStopCh != nil {
		return
	}

	if h.config == nil || !h.shouldPollCursorOverlays(mode) {
		return
	}
	// Grid modes skip the manager's resize, so the indicators may still be
	// sized for another monitor.
	h.resizeIndicators()

	stopCh := make(chan struct{})
	doneCh := make(chan struct{})
	ticker := time.NewTicker(indicatorPollInterval)
	h.indicatorStopCh = stopCh
	h.indicatorDoneCh = doneCh

	h.indicatorTicker = ticker

	go h.outer.runIndicatorPolling(stopCh, doneCh, ticker)
}

// runIndicatorPolling is the polling loop. It exits when stopCh closes.
func (h *Handler) runIndicatorPolling(
	stopCh chan struct{},
	doneCh chan struct{},
	ticker *time.Ticker,
) {
	defer close(doneCh)

	ctx, cancel := context.WithCancel(h.ctx)
	defer cancel()

	// Cancel on stop so a hung call unblocks.
	go func() {
		select {
		case <-stopCh:
			cancel()
		case <-ctx.Done():
		}
	}()

	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			// Narrows the window for a draw after stop.
			select {
			case <-stopCh:
				return
			default:
			}

			h.pollIndicatorsOnce(ctx)
		}
	}
}

// indicatorSnapshot is what one tick decides to draw, read under h.mu.
type indicatorSnapshot struct {
	showModeIndicator  bool
	stickyEnabled      bool
	stickyActive       bool
	stickySymbols      string
	showVirtualPointer bool
	stickyPoint        image.Point
}

// indicatorTickPlan is one tick's decision, made under h.mu and run by
// pollIndicatorsOnce after release.
type indicatorTickPlan struct {
	// resizeIndicators means the screen bounds changed. Resize and skip the
	// draw this tick.
	resizeIndicators bool

	snap indicatorSnapshot
}

// pollIndicatorsOnce runs one tick. It reads the cursor, plans under h.mu and
// draws after release. A contended lock skips the tick.
func (h *Handler) pollIndicatorsOnce(ctx context.Context) {
	reqCtx, reqCancel := context.WithTimeout(ctx, indicatorPollTimeout)
	cursorX, cursorY, err := h.modeIndicatorService.GetCursorPosition(reqCtx)

	reqCancel()

	if err != nil {
		return
	}

	plan, ok := h.planIndicatorTick(ctx, cursorX, cursorY)
	if !ok {
		return
	}

	if plan.resizeIndicators {
		h.resizeIndicators()

		return
	}

	h.drawIndicators(plan.snap, cursorX, cursorY)

	// macOS can reveal the cursor (right-click menu, Mission Control).
	// Rate limited to about 2 Hz.
	h.rehideSystemCursor()

	// One flush so partial updates never show.
	if h.overlayPort != nil {
		h.overlayPort.Flush()
	}
}

// planIndicatorTick takes h.mu and returns this tick's plan. It uses TryLock
// because stopIndicatorPolling holds h.mu while waiting on indicatorDoneCh. A
// contended tick returns ok == false.
func (h *Handler) planIndicatorTick(
	ctx context.Context,
	cursorX, cursorY int,
) (indicatorTickPlan, bool) {
	if !h.mu.TryLock() {
		return indicatorTickPlan{}, false
	}
	defer h.mu.Unlock()

	if !image.Pt(cursorX, cursorY).In(h.screenBounds) && h.system != nil &&
		h.adoptChangedScreenBounds(ctx) {
		return indicatorTickPlan{resizeIndicators: true}, true
	}

	return indicatorTickPlan{snap: h.snapshotIndicators(cursorX, cursorY)}, true
}

// snapshotIndicators reads everything one tick's draw needs. Caller must hold
// h.mu.
func (h *handlerState) snapshotIndicators(cursorX, cursorY int) indicatorSnapshot {
	snap := indicatorSnapshot{
		showModeIndicator:  h.modeIndicatorEnabled(h.appState.CurrentMode()),
		stickyEnabled:      h.stickyModifiersEnabled(),
		showVirtualPointer: h.shouldShowCursorFollowingVirtualPointer(),
	}

	// Active means modifiers are held and have symbols to draw.
	if mods := h.stickyModifiers(); mods != 0 {
		snap.stickySymbols = stickyindicator.ModifierSymbolsString(mods)
		snap.stickyActive = snap.stickySymbols != ""
	}

	snap.stickyPoint = h.stickyIndicatorAnchor(image.Pt(cursorX, cursorY))

	return snap
}

// adoptChangedScreenBounds re-reads the screen bounds and reports whether they
// changed. Caller must hold h.mu. The caller resizes after release.
func (h *handlerState) adoptChangedScreenBounds(ctx context.Context) bool {
	boundsCtx, boundsCancel := context.WithTimeout(ctx, indicatorPollTimeout)
	newBounds, boundsErr := h.system.ScreenBounds(boundsCtx)

	boundsCancel()

	if boundsErr != nil || newBounds == h.screenBounds {
		return false
	}

	h.setScreenBounds(newBounds)

	return true
}

// resizeIndicators sizes each indicator to the active screen. The poller calls
// it off h.mu, startIndicatorPolling under it. On macOS it dispatches to the
// main queue.
func (h *handlerState) resizeIndicators() {
	h.modeIndicatorService.ResizeToActiveScreen()
	h.stickyIndicatorService.ResizeToActiveScreen()
	h.virtualPointerService.ResizeToActiveScreen()
}

// drawIndicators shows, moves or hides each indicator from one snapshot, off
// h.mu. Coordinates are global, and the backend clamps them to the display.
func (h *Handler) drawIndicators(snap indicatorSnapshot, cursorX, cursorY int) {
	if snap.showModeIndicator {
		h.modeIndicatorService.Show()
		h.modeIndicatorService.UpdateIndicatorPosition(cursorX, cursorY)
	} else {
		h.modeIndicatorService.Hide()
	}

	if snap.stickyEnabled {
		if snap.stickyActive {
			h.stickyIndicatorService.Show()
			h.stickyIndicatorService.UpdateIndicatorPosition(
				snap.stickyPoint.X,
				snap.stickyPoint.Y,
				snap.stickySymbols,
			)
		} else {
			h.stickyIndicatorService.Hide()
		}
	}

	if snap.showVirtualPointer {
		h.virtualPointerService.Show()
		h.virtualPointerService.UpdateIndicatorPosition(cursorX, cursorY)
	} else {
		h.virtualPointerService.Hide()
	}
}

// stopIndicatorPolling stops the poller and hides the indicators.
func (h *handlerState) stopIndicatorPolling() {
	if h.indicatorStopCh != nil {
		close(h.indicatorStopCh)
		h.indicatorStopCh = nil
	}

	if h.indicatorDoneCh != nil {
		<-h.indicatorDoneCh
		h.indicatorDoneCh = nil
	}
	// Hide only after the goroutine exits, so a late tick can't redraw.
	h.modeIndicatorService.Hide()
	h.stickyIndicatorService.Hide()

	// The virtual pointer replaces the hidden system cursor, so it stays
	// while the cursor is hidden.
	if !h.shouldShowCursorFollowingVirtualPointer() {
		h.hideCursorFollowingVirtualPointer()
	}

	if h.indicatorTicker != nil {
		h.indicatorTicker.Stop()
		h.indicatorTicker = nil
	}
}

func (h *handlerState) modeIndicatorEnabled(mode domain.Mode) bool {
	if h.config == nil {
		return false
	}

	switch mode {
	case domain.ModeIdle:
		return false
	case domain.ModeScroll:
		return h.config.ModeIndicator.Scroll.Enabled
	case domain.ModeHints:
		return h.config.ModeIndicator.Hints.Enabled
	case domain.ModeGrid:
		return h.config.ModeIndicator.Grid.Enabled
	case domain.ModeRecursiveGrid:
		return h.config.ModeIndicator.RecursiveGrid.Enabled
	case domain.ModeBisect:
		return h.config.ModeIndicator.Bisect.Enabled
	case domain.ModeMonitorSelect:
		return h.config.ModeIndicator.MonitorSelect.Enabled
	case domain.ModeVim:
		return h.config.ModeIndicator.Vim.Enabled
	case domain.ModeCustom:
		// Declared modes show an indicator when given text.
		return h.config.Modes[h.appState.CustomModeName()].Indicator != ""
	default:
		return false
	}
}

// stickyIndicatorAnchor returns where the sticky modifier indicator sits. A
// mode tracking a selection anchors it there, others at the cursor.
func (h *handlerState) stickyIndicatorAnchor(cursorPoint image.Point) image.Point {
	tracker, ok := activeModeExtension[selectionTracker](h)
	if !ok {
		return cursorPoint
	}

	anchor, anchored := tracker.SelectionAnchor()
	if !anchored {
		return cursorPoint
	}

	return anchor
}
