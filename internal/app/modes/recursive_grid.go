package modes

import (
	"image"
	"math"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/components"
	componentrecursivegrid "github.com/y3owk1n/neru/v2/internal/app/components/recursivegrid"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/geometry"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/domain/recursivegrid"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// activateRecursiveGridModeWithAction activates recursive-grid mode with the
// activation's flags. With --zoom-to-depth it drills down to that
// depth at the cursor position before waiting for input.
func (h *handlerState) activateRecursiveGridModeWithAction(activation modecmd.Activation) {
	// Detect refresh before validation so re-activation gets a partial cleanup.
	isRefresh := h.appState.CurrentMode() == domain.ModeRecursiveGrid

	actionEnum, activated := h.activateModeBase(
		domain.ModeNameRecursiveGrid,
		h.config.RecursiveGrid.Enabled,
		action.TypeMoveMouse,
		"",
	)
	if !activated {
		if isRefresh {
			h.exitMode()
		}

		return
	}

	actionString := domain.ActionString(actionEnum)

	if isRefresh {
		// A refresh (e.g. --repeat) only stops polling. Mode and event tap are
		// already set, and the overlay is redrawn below.
		h.stopIndicatorPolling()
	} else {
		// Keep the keyboard across the switch. Release at return if no mode is
		// entered.
		defer h.exitModeForTransition()()
	}

	var screenBounds image.Rectangle

	if h.system != nil {
		b, err := h.system.ScreenBounds(h.ctx)
		if err == nil {
			screenBounds = b
		} else if !derrors.IsNotSupported(err) {
			h.logger.Warn("Failed to get screen bounds for recursive grid", zap.Error(err))
		}
	}

	h.setScreenBounds(screenBounds)

	scope := h.resolveCaptureScope(
		domain.ModeNameRecursiveGrid,
		activation,
		&h.config.RecursiveGrid,
	)

	// The region is global. The overlay draws in screen local space.
	region := h.captureStart(domain.ModeNameRecursiveGrid, screenBounds, scope).
		Sub(screenBounds.Min)

	h.initializeRecursiveGridManager(region)

	var cursorShouldFollow bool
	if isRefresh && activation.CursorFollowSelection == nil && h.recursiveGrid.Context != nil {
		cursorShouldFollow = h.recursiveGrid.Context.CursorFollowSelection()
	} else {
		cursorShouldFollow = resolveCursorFollowSelection(activation.CursorFollowSelection)
	}

	// Zoom from the user's cursor, read before it moves to the grid center.
	// Skipped on refresh, so a repeat or screen change doesn't drag the user
	// back down a level they left.
	if activation.ZoomToDepth != nil && *activation.ZoomToDepth > 0 &&
		h.recursiveGrid.Manager != nil &&
		!isRefresh {
		cursorPos, posErr := h.actionService.CursorPosition(h.ctx)
		if posErr == nil {
			localCursorPos := geometry.ConvertToLocalCoordinates(cursorPos, h.screenBounds)
			h.recursiveGrid.Manager.ZoomToPoint(localCursorPos, *activation.ZoomToDepth)
		} else {
			h.logger.Warn("Failed to get cursor position for zoom", zap.Error(posErr))
		}
	}

	// Select the first grid's center unless a zoom was requested. A zoom
	// selects below, after the flags are written.
	isZoomRequested := activation.ZoomToDepth != nil && *activation.ZoomToDepth > 0 && !isRefresh
	if !isZoomRequested {
		h.selectRecursiveGridCenter(cursorShouldFollow, "Failed to move cursor to initial center")
	}

	// Write the activation's flags into the context.
	if h.recursiveGrid.Context != nil {
		applyRecursiveGridFlags(
			h.recursiveGrid.Context,
			activation,
			isRefresh,
			cursorShouldFollow,
		)
		h.recursiveGrid.Context.SetCaptureScope(scope)
	}

	// After a zoom, select the zoomed center and let the user refine. The
	// pending action fires on the next manual selection, as in normal grid.
	if isZoomRequested {
		h.selectRecursiveGridCenter(cursorShouldFollow, "Failed to move cursor after zoom")
	}

	// Show the first frame. A backend that can't draw it logs and the mode
	// stays open.
	h.showFrame(h.recursiveGridFrame(), "show recursive-grid overlay")

	// A refresh already has the mode and event tap set.
	if !isRefresh {
		h.enterMode(domain.ModeRecursiveGrid)
	}

	h.logger.Info("Recursive-grid mode activated",
		activationLogFields(actionString, scope, activation)...)

	h.startIndicatorPolling(domain.ModeRecursiveGrid)
}

// recursiveGridMinSize is the configured minimum cell size in the pixels the
// active screen is measured in. The configured values are apparent sizes.
func (h *handlerState) recursiveGridMinSize() (int, int) {
	scale := h.screenScale(h.screenBounds)

	return int(math.Round(float64(h.config.RecursiveGrid.MinSizeWidth) * scale)),
		int(math.Round(float64(h.config.RecursiveGrid.MinSizeHeight) * scale))
}

// initializeRecursiveGridManager initializes the recursive-grid manager.
func (h *handlerState) initializeRecursiveGridManager(screenBounds image.Rectangle) {
	if h.recursiveGrid == nil {
		h.recursiveGrid = &components.RecursiveGridComponent{
			Context: &componentrecursivegrid.Context{},
		}
	}

	// Per-depth layout and key overrides from config layers.
	depthLayouts := make(map[int]recursivegrid.DepthLayout, len(h.config.RecursiveGrid.Layers))
	depthKeys := make(map[int]string, len(h.config.RecursiveGrid.Layers))

	for _, layer := range h.config.RecursiveGrid.Layers {
		depthLayouts[layer.Depth] = recursivegrid.DepthLayout{
			GridCols: layer.GridCols,
			GridRows: layer.GridRows,
		}
		depthKeys[layer.Depth] = layer.Keys
	}

	minWidth, minHeight := h.recursiveGridMinSize()

	h.recursiveGrid.Manager = recursivegrid.NewManagerWithLayers(
		screenBounds,
		h.config.RecursiveGrid.Keys,
		minWidth,
		minHeight,
		h.config.RecursiveGrid.MaxDepth,
		domain.GridDimensions{
			Rows: h.config.RecursiveGrid.GridRows,
			Cols: h.config.RecursiveGrid.GridCols,
		},
		depthLayouts,
		depthKeys,
		recursivegrid.SelectionCallbacks{
			OnUpdate: func(center image.Point) {
				absoluteCenter := geometry.ConvertToAbsoluteCoordinates(center, h.screenBounds)
				if h.recursiveGrid != nil && h.recursiveGrid.Context != nil {
					h.recursiveGrid.Context.SetSelectionPoint(absoluteCenter)
				}

				h.updateRecursiveGridOverlay()
			},
			OnComplete: func(point image.Point) {
				h.logger.Debug("Recursive-grid selection complete",
					zap.Int("x", point.X),
					zap.Int("y", point.Y))
			},
		},
		h.logger,
	)
}

// handleRecursiveGridKey handles key processing for recursive-grid mode.
func (h *handlerState) handleRecursiveGridKey(key string) {
	ctx := h.ctx

	if h.recursiveGrid == nil || h.recursiveGrid.Manager == nil {
		h.logger.Debug("Recursive-grid manager is nil, ignoring key press")

		return
	}

	center, completed := h.recursiveGrid.Manager.HandleInput(key)

	if completed {
		// Always store the target. Move only when tracking or an action commits.
		absoluteCenter := geometry.ConvertToAbsoluteCoordinates(center, h.screenBounds)
		h.recursiveGrid.Context.SetSelectionPoint(absoluteCenter)

		repeat := h.recursiveGrid.Context.Repeat()
		pendingAction := h.recursiveGrid.Context.PendingAction()
		pendingModifier := h.recursiveGrid.Context.PendingModifier()
		cursorFollowSelection := h.recursiveGrid.Context.CursorFollowSelection()
		captureScope := h.recursiveGrid.Context.CaptureScope()

		if pendingAction == nil && !repeat && !cursorFollowSelection {
			h.refreshRecursiveGridVirtualPointer()

			return
		}

		h.moveCursorAndHandleAction(
			absoluteCenter,
			pendingAction,
			pendingModifier,
			repeat, // Re-activate recursive-grid mode when --repeat is set
			func() {
				h.activateRecursiveGridModeWithAction(modecmd.Activation{
					Mode:                  domain.ModeRecursiveGrid,
					Action:                pendingAction,
					Modifier:              pendingModifier,
					Repeat:                &repeat,
					CursorFollowSelection: &cursorFollowSelection,
					CaptureScope:          &captureScope,
					// No zoom on repeat. OnExit stays nil to keep the stored
					// steps.
				})
			},
		)
	} else if !center.Eq(image.Point{}) {
		// Preview the center point.
		absoluteCenter := geometry.ConvertToAbsoluteCoordinates(center, h.screenBounds)
		h.recursiveGrid.Context.SetSelectionPoint(absoluteCenter)

		if !h.recursiveGrid.Context.CursorFollowSelection() {
			return
		}

		moveErr := h.actionService.MoveCursorToPoint(ctx, absoluteCenter)
		if moveErr != nil {
			h.logger.Error("Failed to move cursor", zap.Error(moveErr))
		}
	}
}

// updateRecursiveGridOverlay redraws the whole recursive grid. Runs on every
// keystroke in the mode.
func (h *handlerState) updateRecursiveGridOverlay() {
	if h.recursiveGrid == nil || h.recursiveGrid.Manager == nil {
		return
	}

	h.redrawFrame(h.recursiveGridFrame(), "update recursive-grid overlay")
}

// recursiveGridFrame describes the recursive grid as it stands: the zoomed
// region, its keys, a preview of the next depth, and the pointer.
//
// This is where separate row and column counts become one
// domain.GridDimensions (#1313). Swapping them here transposes every cell on
// every backend. TestRecursiveGridFrame_NonSquare
// tests it.
func (h *handlerState) recursiveGridFrame() ports.RecursiveGridFrame {
	if h.recursiveGrid == nil || h.recursiveGrid.Manager == nil {
		return ports.RecursiveGridFrame{}
	}

	manager := h.recursiveGrid.Manager
	currentDepth := manager.CurrentDepth()

	// Resolve the next depth's layout and keys for the sub-key preview. Skip
	// it when the grid can't divide further (max depth or min size).
	var next ports.RecursiveGridLayout

	if manager.CanDivide() {
		nextDepth := currentDepth + 1
		layout := manager.CurrentGrid().LayoutForDepth(nextDepth)
		next = ports.RecursiveGridLayout{
			Keys:       manager.KeysForDepth(nextDepth),
			Dimensions: domain.GridDimensions{Rows: layout.GridRows, Cols: layout.GridCols},
		}
	}

	return ports.RecursiveGridFrame{
		Bounds: manager.CurrentBounds(),
		Depth:  currentDepth,
		Layout: ports.RecursiveGridLayout{
			Keys:       manager.Keys(),
			Dimensions: domain.GridDimensions{Rows: manager.GridRows(), Cols: manager.GridCols()},
		},
		NextLayout: next,
		Pointer:    h.recursiveGridPointer(),
	}
}

// cleanupRecursiveGridMode handles cleanup for recursive-grid mode.
func (h *handlerState) cleanupRecursiveGridMode() {
	if h.recursiveGrid != nil {
		h.recursiveGrid.Context.Reset()

		if h.recursiveGrid.Manager != nil {
			h.recursiveGrid.Manager.Reset()
		}

		// Hide the virtual pointer explicitly, so cleanup doesn't depend on
		// the overlay clear resetting it.
		h.updateGridPointer(domain.ModeRecursiveGrid, ports.GridPointer{})
	}

	// Stop polling before the frame is cleared, or a late tick puts an
	// indicator back.
	h.stopIndicatorPolling()
}

// applyRecursiveGridFlags writes the activation's flags into ctx. A refresh
// writes only what it was given. A fresh activation writes every field.
func applyRecursiveGridFlags(
	ctx *componentrecursivegrid.Context,
	activation modecmd.Activation,
	isRefresh bool,
	cursorShouldFollow bool,
) {
	if isRefresh {
		if activation.Action != nil {
			ctx.SetPendingAction(activation.Action)
		}

		if activation.OnExit != nil {
			ctx.SetOnExit(activation.OnExit)
		}

		if activation.Modifier != nil {
			ctx.SetPendingModifier(activation.Modifier)
		}

		if activation.Repeat != nil {
			ctx.SetRepeat(*activation.Repeat)
		}

		if activation.CursorFollowSelection != nil {
			ctx.SetCursorFollowSelection(*activation.CursorFollowSelection)
		}

		return
	}

	ctx.SetPendingAction(activation.Action)
	ctx.SetOnExit(activation.OnExit)
	ctx.SetPendingModifier(activation.Modifier)
	ctx.SetRepeat(activation.Repeat != nil && *activation.Repeat)
	ctx.SetCursorFollowSelection(cursorShouldFollow)
}

// selectRecursiveGridCenter marks the current grid's center as the selection
// and moves the cursor there when it follows the selection.
func (h *handlerState) selectRecursiveGridCenter(cursorShouldFollow bool, moveFailMsg string) {
	if h.recursiveGrid.Manager == nil {
		return
	}

	center := h.recursiveGrid.Manager.CurrentGrid().CurrentCenter()

	absoluteCenter := geometry.ConvertToAbsoluteCoordinates(center, h.screenBounds)
	if h.recursiveGrid.Context != nil {
		h.recursiveGrid.Context.SetSelectionPoint(absoluteCenter)
	}

	if cursorShouldFollow {
		err := h.actionService.MoveCursorToPoint(h.ctx, absoluteCenter)
		if err != nil {
			h.logger.Warn(moveFailMsg, zap.Error(err))
		}
	}
}
