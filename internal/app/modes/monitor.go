package modes

import (
	"context"
	"image"
	"slices"
	"strings"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/event"
	"github.com/y3owk1n/neru/internal/domain/geometry"
	domainGrid "github.com/y3owk1n/neru/internal/domain/grid"
	domainHint "github.com/y3owk1n/neru/internal/domain/hint"
	"github.com/y3owk1n/neru/internal/ports"
)

// MonitorDirection selects how MoveMonitor picks the target monitor.
type MonitorDirection int

const (
	// MonitorDirectionNext advances forward through the monitor list.
	MonitorDirectionNext MonitorDirection = 1
	// MonitorDirectionPrevious steps backward through the monitor list.
	MonitorDirectionPrevious MonitorDirection = -1
)

// MoveMonitor moves the cursor to the center of the next or previous monitor
// and redraws the active mode there. For a named display see
// `move_monitor --name <monitor-name>`.
func (h *Handler) MoveMonitor(
	ctx context.Context,
	direction MonitorDirection,
) error {
	// Rapid presses each run on a goroutine. Unserialized, a second call reads
	// ScreenBounds mid animation and races the first redraw.
	h.moveMonitorMu.Lock()
	defer h.moveMonitorMu.Unlock()

	if h.system == nil {
		return derrors.New(derrors.CodeNotSupported, "system port unavailable")
	}

	if h.actionService == nil {
		return derrors.New(derrors.CodeActionFailed, "action service not available")
	}

	// On Wayland the cursor position is cached and goes stale when the user
	// moves the mouse, so refresh it before picking "next" (#1279). Off h.mu.
	h.syncCursorPosition(ctx)

	targetBounds, targetDisplayName, err := h.resolveMonitorTarget(ctx, direction)
	if err != nil {
		return err
	}

	return h.moveCursorToMonitor(ctx, targetBounds, targetDisplayName)
}

// MoveMonitorByName moves the cursor to a specific monitor by name.
// If the mode overlay is active, it refreshes onto the new monitor.
func (h *Handler) MoveMonitorByName(
	ctx context.Context,
	monitorName string,
) error {
	h.moveMonitorMu.Lock()
	defer h.moveMonitorMu.Unlock()

	if h.system == nil {
		return derrors.New(derrors.CodeNotSupported, "system port unavailable")
	}

	if h.actionService == nil {
		return derrors.New(derrors.CodeActionFailed, "action service not available")
	}

	// The move event needs the real starting display.
	h.syncCursorPosition(ctx)

	screens, err := h.system.Screens(ctx)
	if err != nil {
		return err
	}

	if len(screens) == 0 {
		return derrors.New(derrors.CodeInvalidInput, "no monitors detected")
	}

	screen, found := ports.ScreenByName(screens, monitorName)
	if !found {
		return derrors.Newf(
			derrors.CodeInvalidInput,
			"monitor not found: %s, available: %s",
			monitorName,
			strings.Join(ports.ScreenNames(screens), ", "),
		)
	}

	return h.moveCursorToMonitor(ctx, screen.Bounds, screen.Name)
}

// moveCursorToMonitor clears the mode's frame, warps the cursor to the center
// of bounds and redraws the mode there. The order matters, since sizing the
// overlay reads the mouse position. A failed warp redraws on the old display.
func (h *Handler) moveCursorToMonitor(
	ctx context.Context,
	bounds image.Rectangle,
	monitorName string,
) error {
	center := image.Point{
		X: bounds.Min.X + bounds.Dx()/2,
		Y: bounds.Min.Y + bounds.Dy()/2,
	}

	from, fromErr := h.system.ScreenBounds(ctx)

	sourceBounds, hasActiveOverlay := h.clearFrameForMonitorMove()

	err := h.actionService.MoveCursorToPointAndWait(ctx, center, true)
	if err != nil {
		if hasActiveOverlay {
			h.refreshActiveModeForMonitorMove(ctx, sourceBounds)
		}

		return err
	}

	h.logger.Debug("Moved cursor to monitor",
		zap.String("monitor", monitorName),
		zap.Int("x", center.X),
		zap.Int("y", center.Y),
	)

	h.publishMonitorMove(from, fromErr, bounds, monitorName)

	h.refreshActiveModeForMonitorMove(ctx, bounds)

	return nil
}

// publishMonitorMove publishes a move to bounds unless the cursor started
// there. An unreadable start counts as a different display. Caller holds
// moveMonitorMu, which keeps events in order.
func (h *handlerState) publishMonitorMove(
	from image.Rectangle,
	fromErr error,
	bounds image.Rectangle,
	monitorName string,
) {
	if fromErr == nil && from == bounds {
		return
	}

	h.events.Publish(event.Event{Name: event.MonitorMove, Monitor: monitorName})
}

// resolveMonitorTarget returns the bounds and name of the monitor after the
// one under the cursor, in direction.
func (h *Handler) resolveMonitorTarget(
	ctx context.Context,
	direction MonitorDirection,
) (image.Rectangle, string, error) {
	screens, err := h.system.Screens(ctx)
	if err != nil {
		return image.Rectangle{}, "", err
	}

	// Cycle in monitor_select's order. Mirrored outputs share bounds and count
	// once, or next would stop there.
	screens = slices.Clone(screens)
	slices.SortStableFunc(screens, func(left, right ports.Screen) int {
		return compareSpatially(left.Bounds, left.Name, right.Bounds, right.Name)
	})
	screens = slices.CompactFunc(screens, func(left, right ports.Screen) bool {
		return left.Bounds == right.Bounds
	})

	if len(screens) == 0 {
		return image.Rectangle{}, "", derrors.New(
			derrors.CodeInvalidInput,
			"no monitors detected",
		)
	}

	if len(screens) == 1 {
		return image.Rectangle{}, "", derrors.New(
			derrors.CodeInvalidInput,
			"only one monitor detected, and move_monitor needs at least two",
		)
	}

	active, err := h.system.ScreenBounds(ctx)
	if err != nil {
		return image.Rectangle{}, "", err
	}

	step := int(direction)
	if step == 0 {
		step = int(MonitorDirectionNext)
	}

	currentIdx := indexOfScreen(screens, active)

	nextIdx := ((currentIdx+step)%len(screens) + len(screens)) % len(screens)
	next := screens[nextIdx]

	return next.Bounds, next.Name, nil
}

// indexOfScreen returns the index of the screen with bounds active, or 0.
func indexOfScreen(screens []ports.Screen, active image.Rectangle) int {
	for idx, screen := range screens {
		if screen.Bounds == active {
			return idx
		}
	}

	return 0
}

// clearFrameForMonitorMove clears the active mode's frame before the warp. In
// the same hold of h.mu it returns the bounds the mode was drawn on and
// whether a mode was open.
func (h *Handler) clearFrameForMonitorMove() (image.Rectangle, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.appState.CurrentMode() == domain.ModeIdle {
		return image.Rectangle{}, false
	}

	h.clearOverlayFrameForRedraw()

	return h.screenBounds, true
}

// refreshActiveModeForMonitorMove redraws the active mode on targetBounds,
// which MoveMonitor already resolved, so it doesn't race the backend's async
// resize. One hold of h.mu (ADR 0004). Idle has no mode entry and draws
// nothing. The lock is taken here so the cursor warp stays outside it.
func (h *Handler) refreshActiveModeForMonitorMove(
	ctx context.Context,
	targetBounds image.Rectangle,
) {
	h.mu.Lock()
	defer h.mu.Unlock()

	mode, exists := h.modes[h.appState.CurrentMode()]
	if !exists {
		return
	}

	mode.RefreshForMonitorMove(ctx, targetBounds)
}

// refreshScrollForMonitorMove draws nothing but switches the overlay back to
// scroll mode for the indicators.
func (h *handlerState) refreshScrollForMonitorMove() {
	h.showFrame(ports.ScrollFrame{}, "refresh scroll after monitor move")
}

// refreshMonitorSelectForMonitorMove redraws the picker panels, which were
// cleared with the frame.
func (h *handlerState) refreshMonitorSelectForMonitorMove() {
	if h.monitorSelect == nil {
		return
	}

	h.showFrame(h.monitorSelectFrame(), "refresh monitor_select after monitor move")
}

// refreshGridForMonitorMove rebuilds the grid on targetBounds without
// re-reading ScreenBounds and shows it.
func (h *handlerState) refreshGridForMonitorMove(targetBounds image.Rectangle) {
	h.setScreenBounds(targetBounds)
	normalizedBounds := geometry.NormalizeToLocalCoordinates(targetBounds)

	gridInstance := domainGrid.NewGridWithOptions(
		h.gridOptionsFor(targetBounds), normalizedBounds, h.logger,
	)
	h.grid.Context.SetGridInstanceValue(gridInstance)

	if h.grid.Manager != nil {
		h.grid.Manager.UpdateGrid(gridInstance)
		h.grid.Manager.Reset()
	}

	h.grid.Context.ClearSelectionPoint()

	if !h.showFrame(ports.GridFrame{Grid: gridInstance}, "refresh grid after monitor move") {
		return
	}

	h.refreshGridVirtualPointer()
}

// refreshRecursiveGridForMonitorMove remaps the recursive grid to targetBounds
// without re-reading ScreenBounds and shows it.
func (h *handlerState) refreshRecursiveGridForMonitorMove(targetBounds image.Rectangle) {
	h.setScreenBounds(targetBounds)

	normalizedBounds := geometry.NormalizeToLocalCoordinates(targetBounds)
	if h.recursiveGrid != nil && h.recursiveGrid.Manager != nil {
		h.recursiveGrid.Manager.CurrentGrid().RemapToNewBounds(normalizedBounds)
		h.recursiveGrid.Manager.CurrentGrid().SetMinSize(h.recursiveGridMinSize())
	} else {
		h.initializeRecursiveGridManager(normalizedBounds)
	}

	if h.recursiveGrid != nil && h.recursiveGrid.Context != nil {
		h.recursiveGrid.Context.ClearSelectionPoint()
	}

	if !h.showFrame(h.recursiveGridFrame(), "refresh recursive-grid after monitor move") {
		return
	}

	h.refreshRecursiveGridVirtualPointer()
}

// refreshHintsForMonitorMove rescans hints on targetBounds without re-reading
// ScreenBounds. It runs under h.mu, walk included, so the session's flags
// can't be cleared mid read. ctx has no deadline, so the walk gets
// HintTimeout.
func (h *handlerState) refreshHintsForMonitorMove(
	ctx context.Context,
	targetBounds image.Rectangle,
) {
	if h.hintService == nil {
		h.logger.Warn("Hint service unavailable after monitor move; exiting hints mode")
		h.exitMode()

		return
	}

	// Supplied targets can't be rescanned on another display.
	if h.hints.Context.TargetsSupplied() {
		h.logger.Debug("Monitor moved under supplied hint targets; exiting hints mode")
		h.exitMode()

		return
	}

	generateCtx, cancelGenerate := context.WithTimeout(ctx, HintTimeout)
	defer cancelGenerate()

	// The focused window stays behind, so scan the whole new screen from now
	// on (axtree ignores scope). The active scan is updated too so a
	// --capture-scope cycle advances from here.
	h.hints.Context.SetCaptureScopeOverride(domain.CaptureScopeScreen)
	h.hints.Context.SetActiveScan(h.hints.Context.ActiveStrategy(), domain.CaptureScopeScreen)

	filterRoles := h.hints.Context.FilterRoles()
	filterTextContains := h.hints.Context.FilterTextContains()
	strategyOverride := h.hints.Context.StrategyOverride()
	captureScopeOverride := h.hints.Context.CaptureScopeOverride()
	labelDirectionOverride := h.hints.Context.LabelDirectionOverride()
	splitWordOverride := h.hints.Context.SplitWord()

	domainHints, err := h.hintService.GenerateHints(
		generateCtx,
		filterRoles,
		filterTextContains,
		"",
		strategyOverride,
		captureScopeOverride,
		labelDirectionOverride,
		splitWordOverride,
	)
	if err != nil {
		h.logger.Warn(
			"Failed to refresh hints after monitor move",
			zap.Error(err),
		)
		h.exitMode()

		return
	}

	if len(domainHints) == 0 {
		h.logger.Warn("No hints generated on target monitor; exiting hints mode")
		h.exitMode()

		return
	}

	h.setScreenBounds(targetBounds)

	filtered := filterHintsForScreen(domainHints, targetBounds)
	if len(filtered) == 0 {
		h.logger.Warn("All hints filtered out on target monitor; exiting hints mode")
		h.exitMode()

		return
	}

	hintCollection := domainHint.NewCollection(filtered)

	// The frame was cleared before the warp, so SetHints draws a full show.
	h.hintsFrameOnScreen = false

	setHintsErr := h.hints.Context.SetHints(hintCollection)
	if setHintsErr != nil {
		h.logger.Warn("Failed to set hints after monitor move", zap.Error(setHintsErr))
		h.exitMode()

		return
	}
}
