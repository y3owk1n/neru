package modes

import (
	"image"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/components/grid"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/geometry"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// activateGridModeWithAction activates grid mode with the activation's flags.
func (h *handlerState) activateGridModeWithAction(activation modecmd.Activation) {
	// Check before validation so a refresh gets partial cleanup.
	isRefresh := h.appState.CurrentMode() == domain.ModeGrid

	actionEnum, activated := h.activateModeBase(
		domain.ModeNameGrid,
		h.config.Grid.Enabled,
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
		// A refresh (such as --repeat) only stops polling. Mode and tap are
		// already right, and the frame below replaces the overlay in place.
		h.stopIndicatorPolling()
	} else {
		// Keep the keyboard across the switch. See exitModeForTransition.
		defer h.exitModeForTransition()()
	}

	scope := h.resolveCaptureScope(domain.ModeNameGrid, activation, &h.config.Grid)
	gridInstance := h.createGridInstance(scope)

	// Reset clears hide_unmatched and the match prefix via the update
	// callback. A refresh skips ClearFrame, so without this, partial input
	// with hide_unmatched hides every cell on macOS. Other activations skip it
	// to avoid a full repaint on Linux.
	if isRefresh && h.grid.Manager != nil {
		h.grid.Manager.Reset()
	}

	h.initializeGridManager(gridInstance)

	// Rebuilt each activation to pick up exit keys from config.
	h.grid.Router = domainGrid.NewRouter(h.grid.Manager, h.logger)

	// The frame replaces any previous mode's content.
	if !h.showFrame(ports.GridFrame{Grid: gridInstance}, "show grid overlay") {
		if isRefresh {
			h.exitMode()
		} else {
			// No mode is entered, so clear the half shown overlay now.
			h.clearOverlayFrame()
		}

		return
	}

	applyGridFlags(h.grid.Context, activation, isRefresh)
	h.grid.Context.SetCaptureScope(scope)
	// Read from the context so a refresh without the flag keeps its value.
	h.grid.Manager.SetSubgridEnabled(!h.grid.Context.NoSubgrid())

	h.grid.Context.ClearSelectionPoint()
	h.refreshGridVirtualPointer()

	// A refresh is already in grid mode with the tap on.
	if !isRefresh {
		h.enterMode(domain.ModeGrid)
	}

	h.logger.Info("Grid mode activated", activationLogFields(actionString, scope, activation)...)

	h.startIndicatorPolling(domain.ModeGrid)
}

// gridOptionsFor returns the grid options with screenBounds' display scale,
// so grids plan in apparent units.
func (h *handlerState) gridOptionsFor(screenBounds image.Rectangle) domainGrid.Options {
	options := h.config.GridOptions()
	options.DisplayScale = h.screenScale(screenBounds)

	return options
}

// createGridInstance builds a grid over scope's region in screen local
// coordinates.
func (h *handlerState) createGridInstance(scope string) *domainGrid.Grid {
	var screenBounds image.Rectangle

	if h.system != nil {
		b, err := h.system.ScreenBounds(h.ctx)
		if err == nil {
			screenBounds = b
		} else if !derrors.IsNotSupported(err) {
			h.logger.Warn("Failed to get screen bounds for grid", zap.Error(err))
		}
	}

	h.setScreenBounds(screenBounds)

	// The region is global. The overlay draws screen local.
	region := h.captureStart(domain.ModeNameGrid, screenBounds, scope).Sub(screenBounds.Min)

	gridInstance := domainGrid.NewGridWithOptions(
		h.gridOptionsFor(screenBounds),
		region,
		h.logger,
	)
	h.grid.Context.SetGridInstanceValue(gridInstance)

	return gridInstance
}

// initializeGridManager builds the grid manager for gridInstance, with update
// and subgrid callbacks.
func (h *handlerState) initializeGridManager(gridInstance *domainGrid.Grid) {
	h.grid.Manager = domainGrid.NewManager(
		gridInstance,
		domain.SubgridDimensions(),
		// Resolved by config.ResolveSublayerKeys, so input and drawing match.
		h.config.Grid.SublayerKeys,
		// Update callback. Redraws and filters matches.
		func(forceRedraw bool) {
			if h.grid.Manager == nil {
				h.logger.Error("Grid manager is nil during update callback")

				return
			}

			input := h.grid.Manager.CurrentInput()

			// Forced only when leaving a subgrid. The overlay erases the
			// subgrid itself.
			if forceRedraw {
				h.redrawFrame(
					ports.GridFrame{Grid: gridInstance, Input: input},
					"restore grid overlay",
				)
			}

			// Per keystroke, so plain calls with no frame (ADR 0003).
			hideUnmatched := h.config.Grid.HideUnmatched && len(input) > 0
			h.setGridHideUnmatched(hideUnmatched)
			h.updateGridMatches(input)
			h.refreshGridVirtualPointer()
		},
		// Subgrid callback. Moves the cursor and shows the subgrid.
		func(cell *domainGrid.Cell) {
			if cell == nil {
				h.logger.Debug("Subgrid cell is nil, ignoring")

				return
			}

			ctx := h.ctx

			absoluteCenter := geometry.ConvertToAbsoluteCoordinates(
				cell.Center(),
				h.screenBounds,
			)

			if h.grid != nil && h.grid.Context != nil {
				h.grid.Context.SetSelectionPoint(absoluteCenter)

				if !h.grid.Context.CursorFollowSelection() {
					// Subgrid and pointer in one call, one repaint (#1492).
					h.showGridSubgrid(cell, h.gridPointer())

					return
				}
			}

			moveCursorErr := h.actionService.MoveCursorToPoint(ctx, absoluteCenter)
			if moveCursorErr != nil {
				h.logger.Error("Failed to move cursor", zap.Error(moveCursorErr))
			}

			// The real cursor is on the selection, so this pointer is hidden.
			// Pass it anyway to overwrite the old one.
			h.showGridSubgrid(cell, h.gridPointer())
		},
		h.logger,
	)
}

// applyGridFlags writes the activation's flags into ctx. A refresh writes only
// what it was given. A fresh activation writes every field.
func applyGridFlags(ctx *grid.Context, activation modecmd.Activation, isRefresh bool) {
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

		if activation.NoSubgrid != nil {
			ctx.SetNoSubgrid(*activation.NoSubgrid)
		}

		return
	}

	ctx.SetPendingAction(activation.Action)
	ctx.SetOnExit(activation.OnExit)
	ctx.SetPendingModifier(activation.Modifier)
	ctx.SetRepeat(activation.Repeat != nil && *activation.Repeat)
	ctx.SetNoSubgrid(activation.NoSubgrid != nil && *activation.NoSubgrid)
	ctx.SetCursorFollowSelection(
		resolveCursorFollowSelection(activation.CursorFollowSelection),
	)
}
