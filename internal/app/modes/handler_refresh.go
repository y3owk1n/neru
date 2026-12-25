package modes

import (
	"context"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	domainHint "github.com/y3owk1n/neru/v2/internal/domain/hint"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// refreshHintsForScreenChange rescans hints on the new display with the
// session's filters and draws them as a transition. It reports whether they
// reached the screen, and every false path has exited the mode. Caller holds
// h.mu, so no re-check (ADR 0004).
func (h *handlerState) refreshHintsForScreenChange(ctx context.Context) bool {
	// Re-read bounds so onUpdate matches the resized overlay.
	if h.system != nil {
		b, err := h.system.ScreenBounds(ctx)
		if err == nil {
			h.setScreenBounds(b)
		} else if !derrors.IsNotSupported(err) {
			h.logger.Warn("Failed to refresh screen bounds after screen change", zap.Error(err))
		}
	}

	// The open search belongs to the old screen.
	if h.hints.Context.SearchActive() {
		h.cancelHintSearch()
	}

	// Supplied targets can't be rescanned and their coordinates are stale.
	if h.hints.Context.TargetsSupplied() {
		h.logger.Debug("Screen changed under supplied hint targets; exiting hints mode")
		h.exitMode()

		return false
	}

	filterRoles := h.hints.Context.FilterRoles()
	filterTextContains := h.hints.Context.FilterTextContains()
	strategyOverride := h.hints.Context.StrategyOverride()
	captureScopeOverride := h.hints.Context.CaptureScopeOverride()
	labelDirectionOverride := h.hints.Context.LabelDirectionOverride()
	splitWordOverride := h.hints.Context.SplitWord()

	// The walk runs under h.mu and ctx has no deadline, so bound it with
	// HintTimeout like activation and monitor move do. SetHints below does the
	// one redraw.
	generateCtx, cancelGenerate := context.WithTimeout(ctx, HintTimeout)
	defer cancelGenerate()

	domainHints, showHintsErr := h.hintService.GenerateHints(
		generateCtx,
		filterRoles,
		filterTextContains,
		"",
		strategyOverride,
		captureScopeOverride,
		labelDirectionOverride,
		splitWordOverride,
	)
	if showHintsErr != nil {
		h.logger.Warn("Failed to refresh hints after screen change", zap.Error(showHintsErr))
		h.exitMode()

		return false
	}

	if len(domainHints) == 0 {
		h.logger.Debug("No hints after screen change refresh")
		h.exitMode()

		return false
	}

	allHints := domainHints

	filtered := filterHintsForScreen(allHints, h.screenBounds)
	if len(filtered) == 0 {
		h.logger.Debug("No hints on active screen after filter; skipping refresh")
		h.exitMode()

		return false
	}

	// Clearing the flag makes SetHints draw a full transition (resize, show,
	// switch) onto the new display.
	h.hintsFrameOnScreen = false

	setHintsErr := h.hints.Context.SetHints(
		domainHint.NewCollection(filtered),
	)
	if setHintsErr != nil {
		// The overlay still shows the old screen's labels at the old size.
		h.logger.Warn("Failed to refresh hints for screen change", zap.Error(setHintsErr))
		h.exitMode()

		return false
	}

	return true
}

// refreshGridForScreenChange rebuilds the grid for the new display, resets
// input, and draws it as a transition. It returns false only when the overlay
// refused the draw. Caller holds h.mu, so no re-check (ADR 0004).
func (h *handlerState) refreshGridForScreenChange() bool {
	// createGridInstance also updates h.screenBounds and the context's grid.
	gridInstance := h.createGridInstance(h.grid.Context.CaptureScope())

	if h.grid.Manager != nil {
		// Keys must match cells against the new geometry.
		h.grid.Manager.UpdateGrid(gridInstance)

		// Old cells and any open subgrid are stale.
		h.grid.Manager.Reset()
	}

	h.grid.Context.ClearSelectionPoint()

	// A transition, so the overlay is resized and shown too.
	if !h.showFrame(
		ports.GridFrame{Grid: gridInstance},
		"refresh grid after screen change",
	) {
		return false
	}

	// Hides the virtual pointer now the selection is gone.
	h.refreshGridVirtualPointer()

	return true
}

// refreshRecursiveGridForScreenChange remaps the recursive grid to the new
// display, keeping the current depth, and draws it as a transition. Caller
// holds h.mu, so no re-check (ADR 0004).
func (h *handlerState) refreshRecursiveGridForScreenChange() {
	// Re-read bounds so they match the resized overlay.
	if h.system != nil {
		b, err := h.system.ScreenBounds(h.ctx)
		if err == nil {
			h.setScreenBounds(b)
		} else if !derrors.IsNotSupported(err) {
			h.logger.Warn("Failed to refresh screen bounds for recursive grid", zap.Error(err))
		}
	}

	// Screen or window, read from the new display.
	scope := ""
	if h.recursiveGrid != nil && h.recursiveGrid.Context != nil {
		scope = h.recursiveGrid.Context.CaptureScope()
	}

	region := h.captureStart(domain.ModeNameRecursiveGrid, h.screenBounds, scope).
		Sub(h.screenBounds.Min)

	if h.recursiveGrid != nil && h.recursiveGrid.Manager != nil {
		// Scale history and current bounds so the zoomed region keeps its place.
		h.recursiveGrid.Manager.CurrentGrid().RemapToNewBounds(region)
		h.recursiveGrid.Manager.CurrentGrid().SetMinSize(h.recursiveGridMinSize())
	} else {
		h.initializeRecursiveGridManager(region)
	}

	if h.recursiveGrid != nil && h.recursiveGrid.Context != nil {
		h.recursiveGrid.Context.ClearSelectionPoint()
	}

	// A transition, so the overlay is resized and shown on the new display too.
	if h.recursiveGrid != nil && h.recursiveGrid.Manager != nil {
		h.showFrame(h.recursiveGridFrame(), "refresh recursive grid after screen change")
	}

	h.refreshRecursiveGridVirtualPointer()
}

// RefreshActiveModeForThemeChange redraws the active mode in the new theme.
// The overlay has already re-resolved its styles. One hold of h.mu (ADR 0004).
// Scroll and idle don't carry the axis. Reports whether the mode redrew.
func (h *Handler) RefreshActiveModeForThemeChange() bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	refresher, ok := activeModeEffect[themeRefresher](&h.handlerState, extensionThemeRefresh)
	if !ok {
		return false
	}

	return refresher.RefreshForThemeChange()
}

// RefreshActiveModeForScreenChange redraws the active mode after a display
// change and reports whether the overlay still needs resizing. One hold of
// h.mu (ADR 0004).
//
// Idle returns false because resizing would show the overlay. Scroll, the
// monitor picker and modes that rebuilt nothing return true. A mode that
// exited for lack of hints also returns false, so the overlay stays hidden.
func (h *Handler) RefreshActiveModeForScreenChange(ctx context.Context) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.appState.CurrentMode() == domain.ModeIdle {
		return false
	}

	refresher, ok := activeModeEffect[screenRefresher](&h.handlerState, extensionScreenRefresh)
	if !ok {
		return true
	}

	overlayResized := refresher.RefreshForScreenChange(ctx)

	return !overlayResized
}
