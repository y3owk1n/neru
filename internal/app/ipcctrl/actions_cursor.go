package ipcctrl

import (
	"context"
	"fmt"
	"image"
	"strings"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/app/modes"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
)

// resolveMouseButtonPhase maps a click with --state or --toggle to the action
// for that phase (left_click --state down becomes left_mouse_down). Without
// either flag the name is returned as is. Non click actions reject the flags.
func resolveMouseButtonPhase(
	actionName string,
	parsed parsedActionArgs,
) (string, *ipc.Response) {
	if !parsed.hasState && !parsed.useToggle {
		return actionName, nil
	}

	if parsed.hasState && parsed.useToggle {
		return "", new(refuseAction("--state and --toggle cannot be used together"))
	}

	actionType, typeErr := action.ParseType(actionName)
	if typeErr != nil {
		return "", new(refuseAction(msgStateOnlyOnClicks))
	}

	button, phase, isMouseButton := actionType.MouseButtonPhase()
	if !isMouseButton || phase != action.PhaseClick {
		return "", new(refuseAction(msgStateOnlyOnClicks))
	}

	targetPhase := action.PhaseToggle

	if parsed.hasState {
		parsedPhase, phaseErr := action.ParsePhase(parsed.stateStr)
		if phaseErr != nil {
			return "", new(refuseAction(phaseErr.Error()))
		}

		targetPhase = parsedPhase
	}

	resolved, ok := action.MouseButtonName(button, targetPhase)
	if !ok {
		return "", new(refuseAction(msgStateOnlyOnClicks))
	}

	return string(resolved), nil
}

func (c *Controller) handleMoveMouseAction(
	ctx context.Context,
	parsed parsedActionArgs,
) (*ipc.Response, error) {
	if parsed.hasX && parsed.hasY {
		if c.ActionService == nil {
			return new(failAction(msgActionServiceNotAvailable)), nil
		}

		moveErr := c.ActionService.MoveMouseTo(ctx, parsed.xVal, parsed.yVal, false)
		if moveErr == nil &&
			c.Modes != nil &&
			shouldClearSelectionAfterMoveMouse(parsed, false) {
			c.Modes.ClearCurrentSelectionPoint()
		}

		return nil, moveErr
	}

	if parsed.useBare && c.ActionService == nil {
		return new(failAction(msgActionServiceNotAvailable)), nil
	}

	targetPoint, pointErrResp := c.resolveMoveMousePoint(ctx, parsed)
	if pointErrResp != nil {
		return pointErrResp, nil
	}

	targetsSelection := parsed.useSelection
	if !targetsSelection && !parsed.useBare {
		if selectionPoint, ok := c.currentSelectionPoint(); ok &&
			targetPoint == selectionPoint {
			targetsSelection = true
		}
	}

	if c.ActionService == nil {
		return new(failAction(msgActionServiceNotAvailable)), nil
	}

	moveErr := c.ActionService.MoveCursorToPointAndWait(ctx, targetPoint)
	if moveErr == nil &&
		c.Modes != nil &&
		shouldClearSelectionAfterMoveMouse(parsed, targetsSelection) {
		c.Modes.ClearCurrentSelectionPoint()
	}

	return nil, moveErr
}

func (c *Controller) handlePointTargetedAction(
	ctx context.Context,
	actionName string,
	parsed parsedActionArgs,
	modifiers action.Modifiers,
) (*ipc.Response, error) {
	if c.ActionService == nil {
		return new(failAction(msgActionServiceNotAvailable)), nil
	}

	targetPoint, pointErrResp := c.resolveMouseActionPoint(ctx, parsed)
	if pointErrResp != nil {
		return pointErrResp, nil
	}

	targetsSelection := parsed.useSelection
	if !targetsSelection && !parsed.useBare {
		if selectionPoint, ok := c.currentSelectionPoint(); ok &&
			targetPoint == selectionPoint {
			targetsSelection = true
		}
	}

	if targetsSelection {
		moveErr := c.ActionService.MoveCursorToPointAndWait(ctx, targetPoint)
		if moveErr != nil {
			c.Logger.Debug("Failed to move cursor to mode selection", zap.Error(moveErr))

			return new(failAction("failed to perform action: " + moveErr.Error())), nil
		}
	}

	return nil, c.ActionService.PerformActionAtPoint(ctx, actionName, targetPoint, modifiers)
}

func (c *Controller) resolveMoveMousePoint(
	ctx context.Context,
	parsed parsedActionArgs,
) (image.Point, *ipc.Response) {
	if parsed.useSelection {
		return c.resolveSelectionPoint()
	}

	if parsed.useBare {
		return c.resolveCurrentCursorPoint(ctx)
	}

	if targetPoint, ok := c.currentSelectionPoint(); ok {
		return targetPoint, nil
	}

	return image.Point{}, new(
		refuseAction(
			"move_mouse requires --x and --y flags, --center, --window, active selection, or --bare",
		),
	)
}

func (c *Controller) resolveMouseActionPoint(
	ctx context.Context,
	parsed parsedActionArgs,
) (image.Point, *ipc.Response) {
	if parsed.useSelection {
		return c.resolveSelectionPoint()
	}

	if !parsed.useBare {
		if targetPoint, ok := c.currentSelectionPoint(); ok {
			return targetPoint, nil
		}
	}

	return c.resolveCurrentCursorPoint(ctx)
}

func (c *Controller) resolveCurrentCursorPoint(
	ctx context.Context,
) (image.Point, *ipc.Response) {
	cursorPos, posErr := c.ActionService.CursorPositionForAction(ctx)
	if posErr != nil {
		c.Logger.Debug("Failed to get cursor position", zap.Error(posErr))

		return image.Point{}, new(failAction("failed to get cursor position: " + posErr.Error()))
	}

	return cursorPos, nil
}

func (c *Controller) resolveSelectionPoint() (image.Point, *ipc.Response) {
	if c.Modes == nil {
		return image.Point{}, new(refuseAction(msgSelectionRequiresActiveSelection))
	}

	targetPoint, ok := c.Modes.CurrentSelectionPoint()
	if !ok {
		return image.Point{}, new(refuseAction(msgSelectionRequiresActiveSelection))
	}

	return targetPoint, nil
}

func (c *Controller) currentSelectionPoint() (image.Point, bool) {
	if c.Modes == nil {
		return image.Point{}, false
	}

	return c.Modes.CurrentSelectionPoint()
}

// resolveCursorSlot returns the named slot, or an error response for an
// invalid name.
func resolveCursorSlot(parsed parsedActionArgs) (string, *ipc.Response) {
	if !parsed.hasSlot {
		return state.DefaultCursorSlot, nil
	}

	slot := strings.TrimSpace(parsed.slotName)
	if !action.IsValidCursorSlotName(slot) {
		return "", new(refuseAction(fmt.Sprintf(
			"invalid --slot %q: names start with a letter and may contain "+
				"letters, digits, underscores, and dashes",
			parsed.slotName,
		)))
	}

	return slot, nil
}

func (c *Controller) handleSaveCursorPosAction(
	ctx context.Context,
	parsed parsedActionArgs,
) ipc.Response {
	if c.ActionService == nil {
		return failAction("action service not available")
	}

	slot, slotErr := resolveCursorSlot(parsed)
	if slotErr != nil {
		return *slotErr
	}

	// Settles any running animation first, so the saved point is the target.
	pos, posErr := c.ActionService.CursorPositionForAction(ctx)
	if posErr != nil {
		return failAction("failed to capture cursor position: " + posErr.Error())
	}

	c.cursorSlots.Save(slot, pos)

	return ipc.Response{
		Success: true,
		Message: "cursor position saved to slot " + slot,
		Code:    ipc.CodeOK,
		Data:    map[string]string{slotDataKey: slot},
	}
}

func (c *Controller) handleRestoreCursorPosAction(
	ctx context.Context,
	parsed parsedActionArgs,
) ipc.Response {
	if c.ActionService == nil {
		return failAction("action service not available")
	}

	slot, slotErr := resolveCursorSlot(parsed)
	if slotErr != nil {
		return *slotErr
	}

	// Take reads and clears in one step, so two racing restores can't both
	// move the cursor. The slot stays cleared if the move fails.
	initialPos, present := c.cursorSlots.Take(slot)
	if !present {
		return ipc.Response{
			Success: true,
			Message: "no saved cursor position in slot " + slot,
			Code:    ipc.CodeOK,
			Data:    map[string]string{slotDataKey: slot},
		}
	}

	moveErr := c.ActionService.MoveCursorToPoint(ctx, initialPos)
	if moveErr != nil {
		return failAction("failed to restore cursor position: " + moveErr.Error())
	}

	return ipc.Response{
		Success: true,
		Message: "cursor restored from slot " + slot,
		Code:    ipc.CodeOK,
		Data:    map[string]string{slotDataKey: slot},
	}
}

func (c *Controller) handleCursorVisibilityAction(hide bool) ipc.Response {
	if c.Modes == nil {
		return failAction(msgModesHandlerNotAvailable)
	}

	if !c.Modes.CursorVisibilitySupported() {
		actionName := "show_cursor"
		if hide {
			actionName = "hide_cursor"
		}

		return failWith(ipc.CodeNotSupported, actionName+" is not supported on this platform")
	}

	if hide {
		c.Modes.HideSystemCursor()

		return succeed("system cursor hidden")
	}

	c.Modes.ShowSystemCursor()

	return succeed("system cursor shown")
}

// handleMoveMonitorAction moves the cursor and any mode overlay to the monitor
// named by --name, or cycles to the next one (--previous goes back).
func (c *Controller) handleMoveMonitorAction(
	ctx context.Context,
	parsed parsedActionArgs,
) ipc.Response {
	if parsed.hasMonitorName && parsed.usePrevious {
		return refuseAction("--previous cannot be used with --name")
	}

	if c.Modes == nil {
		return failAction(msgModesHandlerNotAvailable)
	}

	if parsed.hasMonitorName {
		c.Logger.Debug("Moving to monitor by name via IPC",
			zap.String("monitor", parsed.monitorName),
		)

		err := c.Modes.MoveMonitorByName(ctx, parsed.monitorName)
		if err != nil {
			c.Logger.Debug("Failed to move to monitor by name", zap.Error(err))

			return failAction("failed to move to monitor: " + err.Error())
		}

		return succeed("move_monitor performed")
	}

	direction := modes.MonitorDirectionNext
	if parsed.usePrevious {
		direction = modes.MonitorDirectionPrevious
	}

	c.Logger.Debug("Cycling monitor via IPC",
		zap.Bool("previous", parsed.usePrevious),
	)

	err := c.Modes.MoveMonitor(ctx, direction)
	if err != nil {
		c.Logger.Debug("Failed to cycle monitor", zap.Error(err))

		return failAction("failed to cycle monitor: " + err.Error())
	}

	return succeed("move_monitor performed")
}
