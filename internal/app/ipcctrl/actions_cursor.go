package ipcctrl

import (
	"context"
	"fmt"
	"image"
	"strings"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/ipc"
	"github.com/y3owk1n/neru/internal/app/modes"
	"github.com/y3owk1n/neru/internal/domain/action"
	"github.com/y3owk1n/neru/internal/domain/state"
)

// resolveMouseButtonPhase maps a click with --state or --toggle to the action
// for that phase (left_click --state down becomes mouse_down). Without either
// flag the name is returned as is. Non click actions reject the flags.
func resolveMouseButtonPhase(
	actionName string,
	parsed parsedActionArgs,
) (string, *ipc.Response) {
	if !parsed.hasState && !parsed.useToggle {
		return actionName, nil
	}

	if parsed.hasState && parsed.useToggle {
		return "", &ipc.Response{
			Success: false,
			Message: "--state and --toggle cannot be used together",
			Code:    ipc.CodeInvalidInput,
		}
	}

	actionType, typeErr := action.ParseType(actionName)
	if typeErr != nil {
		return "", &ipc.Response{
			Success: false,
			Message: msgStateOnlyOnClicks,
			Code:    ipc.CodeInvalidInput,
		}
	}

	button, phase, isMouseButton := actionType.MouseButtonPhase()
	if !isMouseButton || phase != action.PhaseClick {
		return "", &ipc.Response{
			Success: false,
			Message: msgStateOnlyOnClicks,
			Code:    ipc.CodeInvalidInput,
		}
	}

	targetPhase := action.PhaseToggle

	if parsed.hasState {
		parsedPhase, phaseErr := action.ParsePhase(parsed.stateStr)
		if phaseErr != nil {
			return "", &ipc.Response{
				Success: false,
				Message: phaseErr.Error(),
				Code:    ipc.CodeInvalidInput,
			}
		}

		targetPhase = parsedPhase
	}

	resolved, ok := action.MouseButtonName(button, targetPhase)
	if !ok {
		return "", &ipc.Response{
			Success: false,
			Message: msgStateOnlyOnClicks,
			Code:    ipc.CodeInvalidInput,
		}
	}

	return string(resolved), nil
}

func (h *ActionsHandler) handleMoveMouseAction(
	ctx context.Context,
	parsed parsedActionArgs,
) (*ipc.Response, error) {
	if parsed.hasX && parsed.hasY {
		if h.actionService == nil {
			return &ipc.Response{
				Success: false,
				Message: msgActionServiceNotAvailable,
				Code:    ipc.CodeActionFailed,
			}, nil
		}

		moveErr := h.actionService.MoveMouseTo(ctx, parsed.xVal, parsed.yVal, false)
		if moveErr == nil &&
			h.modesHandler != nil &&
			shouldClearSelectionAfterMoveMouse(parsed, false) {
			h.modesHandler.ClearCurrentSelectionPoint()
		}

		return nil, moveErr
	}

	if parsed.useBare && h.actionService == nil {
		return &ipc.Response{
			Success: false,
			Message: msgActionServiceNotAvailable,
			Code:    ipc.CodeActionFailed,
		}, nil
	}

	targetPoint, pointErrResp := h.resolveMoveMousePoint(ctx, parsed)
	if pointErrResp != nil {
		return pointErrResp, nil
	}

	targetsSelection := parsed.useSelection
	if !targetsSelection && !parsed.useBare {
		if selectionPoint, ok := h.currentSelectionPoint(); ok &&
			targetPoint == selectionPoint {
			targetsSelection = true
		}
	}

	if h.actionService == nil {
		return &ipc.Response{
			Success: false,
			Message: msgActionServiceNotAvailable,
			Code:    ipc.CodeActionFailed,
		}, nil
	}

	moveErr := h.actionService.MoveCursorToPointAndWait(ctx, targetPoint)
	if moveErr == nil &&
		h.modesHandler != nil &&
		shouldClearSelectionAfterMoveMouse(parsed, targetsSelection) {
		h.modesHandler.ClearCurrentSelectionPoint()
	}

	return nil, moveErr
}

func (h *ActionsHandler) handlePointTargetedAction(
	ctx context.Context,
	actionName string,
	parsed parsedActionArgs,
	modifiers action.Modifiers,
) (*ipc.Response, error) {
	if h.actionService == nil {
		return &ipc.Response{
			Success: false,
			Message: msgActionServiceNotAvailable,
			Code:    ipc.CodeActionFailed,
		}, nil
	}

	targetPoint, pointErrResp := h.resolveMouseActionPoint(ctx, parsed)
	if pointErrResp != nil {
		return pointErrResp, nil
	}

	targetsSelection := parsed.useSelection
	if !targetsSelection && !parsed.useBare {
		if selectionPoint, ok := h.currentSelectionPoint(); ok &&
			targetPoint == selectionPoint {
			targetsSelection = true
		}
	}

	if targetsSelection {
		moveErr := h.actionService.MoveCursorToPointAndWait(ctx, targetPoint)
		if moveErr != nil {
			h.logger.Debug("Failed to move cursor to mode selection", zap.Error(moveErr))

			return &ipc.Response{
				Success: false,
				Message: "failed to perform action: " + moveErr.Error(),
				Code:    ipc.CodeActionFailed,
			}, nil
		}
	}

	return nil, h.actionService.PerformActionAtPoint(ctx, actionName, targetPoint, modifiers)
}

func (h *ActionsHandler) resolveMoveMousePoint(
	ctx context.Context,
	parsed parsedActionArgs,
) (image.Point, *ipc.Response) {
	if parsed.useSelection {
		return h.resolveSelectionPoint()
	}

	if parsed.useBare {
		return h.resolveCurrentCursorPoint(ctx)
	}

	if targetPoint, ok := h.currentSelectionPoint(); ok {
		return targetPoint, nil
	}

	return image.Point{}, &ipc.Response{
		Success: false,
		Message: "move_mouse requires --x and --y flags, --center, --window, active selection, or --bare",
		Code:    ipc.CodeInvalidInput,
	}
}

func (h *ActionsHandler) resolveMouseActionPoint(
	ctx context.Context,
	parsed parsedActionArgs,
) (image.Point, *ipc.Response) {
	if parsed.useSelection {
		return h.resolveSelectionPoint()
	}

	if !parsed.useBare {
		if targetPoint, ok := h.currentSelectionPoint(); ok {
			return targetPoint, nil
		}
	}

	return h.resolveCurrentCursorPoint(ctx)
}

func (h *ActionsHandler) resolveCurrentCursorPoint(
	ctx context.Context,
) (image.Point, *ipc.Response) {
	cursorPos, posErr := h.actionService.CursorPositionForAction(ctx)
	if posErr != nil {
		h.logger.Debug("Failed to get cursor position", zap.Error(posErr))

		return image.Point{}, &ipc.Response{
			Success: false,
			Message: "failed to get cursor position: " + posErr.Error(),
			Code:    ipc.CodeActionFailed,
		}
	}

	return cursorPos, nil
}

func (h *ActionsHandler) resolveSelectionPoint() (image.Point, *ipc.Response) {
	if h.modesHandler == nil {
		return image.Point{}, &ipc.Response{
			Success: false,
			Message: msgSelectionRequiresActiveSelection,
			Code:    ipc.CodeInvalidInput,
		}
	}

	targetPoint, ok := h.modesHandler.CurrentSelectionPoint()
	if !ok {
		return image.Point{}, &ipc.Response{
			Success: false,
			Message: msgSelectionRequiresActiveSelection,
			Code:    ipc.CodeInvalidInput,
		}
	}

	return targetPoint, nil
}

func (h *ActionsHandler) currentSelectionPoint() (image.Point, bool) {
	if h.modesHandler == nil {
		return image.Point{}, false
	}

	return h.modesHandler.CurrentSelectionPoint()
}

// resolveCursorSlot returns the named slot, or an error response for an
// invalid name.
func resolveCursorSlot(parsed parsedActionArgs) (string, *ipc.Response) {
	if !parsed.hasSlot {
		return state.DefaultCursorSlot, nil
	}

	slot := strings.TrimSpace(parsed.slotName)
	if !action.IsValidCursorSlotName(slot) {
		return "", &ipc.Response{
			Success: false,
			Message: fmt.Sprintf(
				"invalid --slot %q: names start with a letter and may contain "+
					"letters, digits, underscores, and dashes",
				parsed.slotName,
			),
			Code: ipc.CodeInvalidInput,
		}
	}

	return slot, nil
}

func (h *ActionsHandler) handleSaveCursorPosAction(
	ctx context.Context,
	parsed parsedActionArgs,
) ipc.Response {
	if h.actionService == nil {
		return ipc.Response{
			Success: false,
			Message: "action service not available",
			Code:    ipc.CodeActionFailed,
		}
	}

	slot, slotErr := resolveCursorSlot(parsed)
	if slotErr != nil {
		return *slotErr
	}

	// Settles any running animation first, so the saved point is the target.
	pos, posErr := h.actionService.CursorPositionForAction(ctx)
	if posErr != nil {
		return ipc.Response{
			Success: false,
			Message: "failed to capture cursor position: " + posErr.Error(),
			Code:    ipc.CodeActionFailed,
		}
	}

	h.cursorSlots.Save(slot, pos)

	return ipc.Response{
		Success: true,
		Message: "cursor position saved to slot " + slot,
		Code:    ipc.CodeOK,
		Data:    map[string]string{slotDataKey: slot},
	}
}

func (h *ActionsHandler) handleRestoreCursorPosAction(
	ctx context.Context,
	parsed parsedActionArgs,
) ipc.Response {
	if h.actionService == nil {
		return ipc.Response{
			Success: false,
			Message: "action service not available",
			Code:    ipc.CodeActionFailed,
		}
	}

	slot, slotErr := resolveCursorSlot(parsed)
	if slotErr != nil {
		return *slotErr
	}

	// Take reads and clears in one step, so two racing restores can't both
	// move the cursor. The slot stays cleared if the move fails.
	initialPos, present := h.cursorSlots.Take(slot)
	if !present {
		return ipc.Response{
			Success: true,
			Message: "no saved cursor position in slot " + slot,
			Code:    ipc.CodeOK,
			Data:    map[string]string{slotDataKey: slot},
		}
	}

	moveErr := h.actionService.MoveCursorToPoint(ctx, initialPos)
	if moveErr != nil {
		return ipc.Response{
			Success: false,
			Message: "failed to restore cursor position: " + moveErr.Error(),
			Code:    ipc.CodeActionFailed,
		}
	}

	return ipc.Response{
		Success: true,
		Message: "cursor restored from slot " + slot,
		Code:    ipc.CodeOK,
		Data:    map[string]string{slotDataKey: slot},
	}
}

func (h *ActionsHandler) handleCursorVisibilityAction(hide bool) ipc.Response {
	if h.modesHandler == nil {
		return ipc.Response{
			Success: false,
			Message: msgModesHandlerNotAvailable,
			Code:    ipc.CodeActionFailed,
		}
	}

	if !h.modesHandler.CursorVisibilitySupported() {
		actionName := "show_cursor"
		if hide {
			actionName = "hide_cursor"
		}

		return ipc.Response{
			Success: false,
			Message: actionName + " is not supported on this platform",
			Code:    ipc.CodeNotSupported,
		}
	}

	if hide {
		h.modesHandler.HideSystemCursor()

		return ipc.Response{Success: true, Message: "system cursor hidden", Code: ipc.CodeOK}
	}

	h.modesHandler.ShowSystemCursor()

	return ipc.Response{Success: true, Message: "system cursor shown", Code: ipc.CodeOK}
}

// handleMoveMonitorAction moves the cursor and any mode overlay to the monitor
// named by --name, or cycles to the next one (--previous goes back).
func (h *ActionsHandler) handleMoveMonitorAction(
	ctx context.Context,
	parsed parsedActionArgs,
) ipc.Response {
	if parsed.hasMonitorName && parsed.usePrevious {
		return ipc.Response{
			Success: false,
			Message: "--previous cannot be used with --name",
			Code:    ipc.CodeInvalidInput,
		}
	}

	if h.modesHandler == nil {
		return ipc.Response{
			Success: false,
			Message: msgModesHandlerNotAvailable,
			Code:    ipc.CodeActionFailed,
		}
	}

	if parsed.hasMonitorName {
		h.logger.Debug("Moving to monitor by name via IPC",
			zap.String("monitor", parsed.monitorName),
		)

		err := h.modesHandler.MoveMonitorByName(ctx, parsed.monitorName)
		if err != nil {
			h.logger.Debug("Failed to move to monitor by name", zap.Error(err))

			return ipc.Response{
				Success: false,
				Message: "failed to move to monitor: " + err.Error(),
				Code:    ipc.CodeActionFailed,
			}
		}

		return ipc.Response{
			Success: true,
			Message: "move_monitor performed",
			Code:    ipc.CodeOK,
		}
	}

	direction := modes.MonitorDirectionNext
	if parsed.usePrevious {
		direction = modes.MonitorDirectionPrevious
	}

	h.logger.Debug("Cycling monitor via IPC",
		zap.Bool("previous", parsed.usePrevious),
	)

	err := h.modesHandler.MoveMonitor(ctx, direction)
	if err != nil {
		h.logger.Debug("Failed to cycle monitor", zap.Error(err))

		return ipc.Response{
			Success: false,
			Message: "failed to cycle monitor: " + err.Error(),
			Code:    ipc.CodeActionFailed,
		}
	}

	return ipc.Response{
		Success: true,
		Message: "move_monitor performed",
		Code:    ipc.CodeOK,
	}
}
