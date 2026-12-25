package ipcctrl

import (
	"context"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

const (
	// ActionCommand is the IPC command for a mouse or key action. The hotkey
	// layer uses it to spot action steps.
	ActionCommand = action.PrefixAction

	flagCenter         = "--center"
	flagWindow         = "--window"
	flagSelection      = "--selection"
	flagPrevious       = "--previous"
	flagName           = "--name"
	flagBare           = "--bare"
	flagBail           = "--bail"
	flagState          = "--state"
	flagToggle         = "--toggle"
	flagDirection      = "--direction"
	flagCount          = "--count"
	flagSlot           = "--slot"
	flagModifier       = "--modifier"
	flagX              = "--x"
	flagY              = "--y"
	flagDX             = "--dx"
	flagDY             = "--dy"
	flagSteps          = "--steps"
	flagBackward       = "--backward"
	flagConfirmOnLabel = "--confirm-on-label"
	flagStrategy       = "--strategy"
	flagRole           = "--role"
	flagText           = "--text"

	// slotDataKey is the response data key for the slot a cursor action used.
	slotDataKey = "slot"

	msgActionServiceNotAvailable            = "action service not available"
	msgModesHandlerNotAvailable             = "modes handler not available"
	msgSelectionRequiresActiveSelection     = "--selection requires an active mode selection"
	msgSelectionAndBareCannotBeUsedTogether = "--selection and --bare cannot be used together"
	msgStateOnlyOnClicks                    = "--state and --toggle are only supported with " +
		"left_click, right_click, and middle_click"

	// interActionDelay is the pause between actions in a comma separated chain,
	// so the OS counts the clicks as a multi click.
	interActionDelay = 75 * time.Millisecond
)

// handleAction routes one `neru action ...` request to the handler for it.
func (c *Controller) handleAction(ctx context.Context, cmd ipc.Command) ipc.Response {
	if len(cmd.Args) == 0 {
		return refuseAction("action subcommand required (e.g., left_click, right_click)")
	}

	actionName := cmd.Args[0]

	// feed and sleep take raw arguments, so dispatch them before flag parsing.
	if action.IsFeedAction(actionName) {
		return c.handleFeedAction(ctx, cmd.Args[1:])
	}

	if action.Name(actionName) == action.NameSleep {
		return c.handleSleepAction(ctx, cmd.Args[1:])
	}

	removedErr := action.RefuseRemoved(actionName)
	if removedErr != nil {
		return refuseAction(derrors.Message(removedErr))
	}

	parsed, parseFailed := parseActionArgs(cmd.Args[1:])
	if parseFailed {
		return refuseAction("invalid or missing flag value")
	}

	// Every action declares its flags (actionFlagSupport). Handlers below only
	// validate combinations.
	unsupported := rejectUnsupportedFlags(actionName, parsed)
	if unsupported != nil {
		return *unsupported
	}

	// A click with --state or --toggle becomes the matching press, release or
	// toggle action. The requested name is kept for the reply.
	requestedActionName := actionName

	actionName, phaseErrResp := resolveMouseButtonPhase(actionName, parsed)
	if phaseErrResp != nil {
		return *phaseErrResp
	}

	namedResp, handled := c.dispatchByName(ctx, cmd, actionName, parsed)
	if handled {
		return namedResp
	}

	return c.performTargetedAction(ctx, actionName, requestedActionName, parsed)
}

// dispatchByName routes actions identified by name alone and reports whether
// one matched. The rest act on a point.
func (c *Controller) dispatchByName(
	ctx context.Context,
	cmd ipc.Command,
	actionName string,
	parsed parsedActionArgs,
) (ipc.Response, bool) {
	name := action.Name(actionName)

	switch {
	// Scrolling needs only the scroll service, so it goes before the action
	// service checks.
	case action.IsScrollSubAction(actionName):
		return c.handleScrollAction(ctx, actionName, parsed), true

	case name == action.NameReset:
		return c.handleResetAction(), true

	case name == action.NameBackspace:
		return c.handleBackspaceAction(), true

	case name == action.NameMoveCell:
		return c.handleMoveCellAction(parsed), true

	case name == action.NameBisect:
		return c.handleBisectAction(parsed), true

	case name == action.NameWaitForModeExit:
		return c.handleWaitForModeExitAction(ctx, parsed), true

	case name == action.NameSaveCursorPos:
		return c.handleSaveCursorPosAction(ctx, parsed), true

	case name == action.NameRestoreCursorPos:
		return c.handleRestoreCursorPosAction(ctx, parsed), true

	case name == action.NameMoveMonitor:
		return c.handleMoveMonitorAction(ctx, parsed), true

	case name == action.NameCycleHint:
		return c.handleCycleHintAction(ctx, parsed), true

	case name == action.NameSearchHints:
		return c.handleSearchHintsAction(parsed), true

	case name == action.NameRefreshHints:
		return c.handleRefreshHintsAction(), true

	case name == action.NameSessionAction:
		return c.handleSessionAction(ctx), true

	case name == action.NameCopyText:
		return c.handleCopyTextAction(ctx), true

	case name == action.NameSnap:
		return c.handleSnapAction(ctx, parsed), true

	case name == action.NameHideCursor || name == action.NameShowCursor:
		return c.handleCursorVisibilityAction(name == action.NameHideCursor), true

	// A comma separated chain is a multi click. Mouse buttons only.
	case strings.Contains(actionName, ","):
		return c.handleActionChain(ctx, cmd, parsed), true

	default:
		return ipc.Response{}, false
	}
}

// performTargetedAction runs the actions that act on a point: the mouse moves
// and the clicks.
func (c *Controller) performTargetedAction(
	ctx context.Context,
	actionName string,
	requestedActionName string,
	parsed parsedActionArgs,
) ipc.Response {
	modifiers, modErr := action.ParseModifiers(parsed.modifierStr)
	if modErr != nil {
		return refuseAction(modErr.Error())
	}

	flagErrResp := validateActionFlags(actionName, parsed)
	if flagErrResp != nil {
		return *flagErrResp
	}

	// Merge sticky modifiers after --modifier validation, so a sticky modifier
	// can't make move_mouse fail as if given --modifier.
	if c.Modes != nil {
		modifiers |= c.Modes.StickyModifiers()
	}

	moveResp, moved := c.dispatchMouseMove(ctx, actionName, parsed)
	if moved {
		return moveResp
	}

	var (
		err     error
		errResp *ipc.Response
	)

	if actionName == string(action.NameMoveMouse) {
		errResp, err = c.handleMoveMouseAction(ctx, parsed)
	} else {
		errResp, err = c.handlePointTargetedAction(ctx, actionName, parsed, modifiers)
	}

	if errResp != nil {
		return *errResp
	}

	if err != nil {
		c.Logger.Debug("Failed to perform action", zap.Error(err), zap.String("action", actionName))

		return failAction("failed to perform action: " + err.Error())
	}

	return succeed(requestedActionName + " performed")
}

// mouseMove is a mouse move that names its destination and takes no point.
type mouseMove struct {
	// requires runs after the action service check, so a missing service is
	// reported before a missing flag.
	requires func() *ipc.Response

	debugMessage string
	failMessage  string
	fields       []zap.Field

	run func() error
}

// dispatchMouseMove runs moves to the screen center, the focused window's
// center, or a relative offset, and reports whether one applied.
func (c *Controller) dispatchMouseMove(
	ctx context.Context,
	actionName string,
	parsed parsedActionArgs,
) (ipc.Response, bool) {
	isMoveMouse := actionName == string(action.NameMoveMouse)
	offsetX, offsetY := parsed.xVal, parsed.yVal

	switch {
	case isMoveMouse && parsed.hasCenter:
		return c.runMouseMove(actionName, parsed, mouseMove{
			debugMessage: "Moving mouse to center via IPC",
			failMessage:  "Failed to move mouse to center",
			fields:       []zap.Field{zap.Int("offset_x", offsetX), zap.Int("offset_y", offsetY)},
			run: func() error {
				return c.ActionService.MoveMouseToCenter(ctx, offsetX, offsetY)
			},
		}), true

	case isMoveMouse && parsed.hasWindow:
		return c.runMouseMove(actionName, parsed, mouseMove{
			debugMessage: "Moving mouse to window center via IPC",
			failMessage:  "Failed to move mouse to window center",
			fields:       []zap.Field{zap.Int("offset_x", offsetX), zap.Int("offset_y", offsetY)},
			run: func() error {
				return c.ActionService.MoveMouseToCenterOfWindow(ctx, offsetX, offsetY)
			},
		}), true

	case actionName == string(action.NameMoveMouseRelative):
		return c.runMouseMove(actionName, parsed, mouseMove{
			requires: func() *ipc.Response {
				if parsed.hasDX && parsed.hasDY {
					return nil
				}

				return new(refuseAction("move_mouse_relative requires --dx and --dy flags"))
			},
			debugMessage: "Moving mouse relative via IPC",
			failMessage:  "Failed to move mouse relative",
			fields:       []zap.Field{zap.Int("dx", parsed.deltaX), zap.Int("dy", parsed.deltaY)},
			run: func() error {
				return c.ActionService.MoveMouseRelative(ctx, parsed.deltaX, parsed.deltaY, true)
			},
		}), true

	default:
		return ipc.Response{}, false
	}
}

// runMouseMove runs one mouse move. A successful move may clear the mode's
// selection point.
func (c *Controller) runMouseMove(
	actionName string,
	parsed parsedActionArgs,
	move mouseMove,
) ipc.Response {
	if c.ActionService == nil {
		return failAction(msgActionServiceNotAvailable)
	}

	if move.requires != nil {
		refusal := move.requires()
		if refusal != nil {
			return *refusal
		}
	}

	c.Logger.Debug(move.debugMessage, move.fields...)

	err := move.run()
	if err != nil {
		c.Logger.Debug(move.failMessage, zap.Error(err))

		return failAction("failed to perform action: " + err.Error())
	}

	if c.Modes != nil && shouldClearSelectionAfterMoveMouse(parsed, false) {
		c.Modes.ClearCurrentSelectionPoint()
	}

	return succeed(actionName + " performed")
}
