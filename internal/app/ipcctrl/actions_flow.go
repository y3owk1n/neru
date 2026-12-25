package ipcctrl

import (
	"context"
	"fmt"
	"image"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
)

const modeExitPollInterval = 10 * time.Millisecond

// modeExitTimeout caps how long wait_for_mode_exit blocks, so an abandoned
// mode doesn't leak the goroutine.
const modeExitTimeout = 5 * time.Minute

func (c *Controller) handleSleepAction(
	ctx context.Context,
	args []string,
) ipc.Response {
	durationStr := ""
	for idx := 0; idx < len(args); idx++ {
		arg := strings.TrimSpace(args[idx])
		if after, ok := strings.CutPrefix(arg, "--duration="); ok {
			durationStr = after
		} else if arg == "--duration" {
			val, newIdx, ok := extractStringFlag(args, idx, "--duration")
			idx = newIdx

			if ok && val != "" {
				durationStr = val
			}
		} else if !strings.HasPrefix(arg, "--") && arg != "" && durationStr == "" {
			durationStr = arg
		}
	}

	duration, err := parseSleepDuration(durationStr)
	if err != nil {
		return refuseAction(err.Error())
	}

	c.Logger.Debug("Sleep action waiting", zap.Duration("duration", duration))

	// A timer, so daemon shutdown cancels a long sleep.
	timer := time.NewTimer(duration)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return failAction("sleep canceled: " + ctx.Err().Error())
	case <-timer.C:
	}

	return succeed("sleep performed")
}

func parseSleepDuration(durationStr string) (time.Duration, error) {
	if durationStr == "" {
		return 0, derrors.New(
			derrors.CodeInvalidInput,
			"sleep requires a duration (e.g., 0.2s, 200ms)",
		)
	}

	duration, err := time.ParseDuration(durationStr)
	if err == nil {
		if duration <= 0 {
			return 0, derrors.Newf(
				derrors.CodeInvalidInput,
				"sleep duration must be positive, got %s",
				durationStr,
			)
		}

		return duration, nil
	}

	secs, err := strconv.ParseFloat(durationStr, 64)
	if err != nil {
		return 0, derrors.Newf(
			derrors.CodeInvalidInput,
			"invalid sleep duration %q: expected a number (seconds) or a duration string such as 200ms or 1.5s",
			durationStr,
		)
	}

	if secs <= 0 {
		return 0, derrors.Newf(
			derrors.CodeInvalidInput,
			"sleep duration must be positive, got %s",
			durationStr,
		)
	}

	return time.Duration(secs * float64(time.Second)), nil
}

func (c *Controller) handleResetAction() ipc.Response {
	if c.Modes == nil {
		return failAction(msgModesHandlerNotAvailable)
	}

	c.Modes.ResetCurrentMode()

	return succeed("mode reset")
}

func (c *Controller) handleWaitForModeExitAction(
	ctx context.Context,
	parsed parsedActionArgs,
) ipc.Response {
	if c.AppState == nil {
		return failAction("app state not available")
	}

	deadline := time.After(modeExitTimeout)

	ticker := time.NewTicker(modeExitPollInterval)
	defer ticker.Stop()

	for c.AppState.CurrentMode() != domain.ModeIdle {
		select {
		case <-ctx.Done():
			return failAction("wait_for_mode_exit canceled: " + ctx.Err().Error())
		case <-deadline:
			return failAction("wait_for_mode_exit timed out after " + modeExitTimeout.String())
		case <-ticker.C:
		}
	}

	// Always consume the exit reason so a later --bail doesn't read a stale one.
	reason := c.AppState.ConsumeModeExitReason()

	if parsed.useBail && reason != state.ModeExitReasonCompleted {
		return failWith(ipc.CodeChainBail, "mode exited without selection")
	}

	return succeed("mode exited")
}

// handleActionChain runs a comma separated chain of mouse button actions at
// one point. "left_click,left_click" is a double click.
func (c *Controller) handleActionChain(
	ctx context.Context,
	cmd ipc.Command,
	parsed parsedActionArgs,
) ipc.Response {
	actionName := cmd.Args[0]
	actions := strings.Split(actionName, ",")

	if resp := validateActionChain(actions); resp != nil {
		return *resp
	}

	modifiers, modErr := action.ParseModifiers(parsed.modifierStr)
	if modErr != nil {
		return refuseAction(modErr.Error())
	}

	if c.Modes != nil {
		modifiers |= c.Modes.StickyModifiers()
	}

	if parsed.useSelection && parsed.useBare {
		return refuseAction(msgSelectionAndBareCannotBeUsedTogether)
	}

	if c.ActionService == nil {
		return failAction(msgActionServiceNotAvailable)
	}

	// One target point for the whole chain.
	targetPoint, pointErrResp := c.resolveMouseActionPoint(ctx, parsed)
	if pointErrResp != nil {
		return *pointErrResp
	}

	if resp := c.moveToSelectionTarget(ctx, parsed, targetPoint); resp != nil {
		return *resp
	}

	return c.performActionChain(ctx, actionName, actions, targetPoint, modifiers)
}

// validateActionChain refuses a chain containing anything but known mouse
// button actions.
func validateActionChain(actions []string) *ipc.Response {
	for actionIdx, a := range actions {
		trimmed := strings.TrimSpace(a)
		if trimmed == "" {
			return new(refuseAction(fmt.Sprintf(
				"invalid action at position %d: empty action in comma-separated list",
				actionIdx,
			)))
		}

		if !action.IsKnownName(action.Name(trimmed)) {
			return new(refuseAction(fmt.Sprintf(
				"invalid action: %s. Supported actions: %s",
				trimmed,
				action.SupportedNamesString(),
			)))
		}

		if action.IsScrollSubAction(trimmed) {
			return new(refuseAction(fmt.Sprintf(
				"scroll sub-action %q cannot be used in an action chain",
				trimmed,
			)))
		}

		actType, err := action.Name(trimmed).ToType()
		if err != nil || !actType.IsMouseButton() {
			return new(refuseAction(fmt.Sprintf(
				"%q cannot be used in an action chain, which takes only mouse button actions",
				trimmed,
			)))
		}
	}

	return nil
}

// moveToSelectionTarget moves the cursor to the target when it is the mode
// selection, and waits for it to land so the clicks hit the right spot.
func (c *Controller) moveToSelectionTarget(
	ctx context.Context,
	parsed parsedActionArgs,
	targetPoint image.Point,
) *ipc.Response {
	targetsSelection := parsed.useSelection
	if !targetsSelection && !parsed.useBare {
		if selectionPoint, ok := c.currentSelectionPoint(); ok &&
			targetPoint == selectionPoint {
			targetsSelection = true
		}
	}

	if !targetsSelection {
		return nil
	}

	moveErr := c.ActionService.MoveCursorToPointAndWait(ctx, targetPoint)
	if moveErr != nil {
		c.Logger.Debug("Failed to move cursor to mode selection", zap.Error(moveErr))

		return new(failAction("failed to perform action: " + moveErr.Error()))
	}

	return nil
}

// performActionChain fires each action at the same point with the same
// modifiers.
func (c *Controller) performActionChain(
	ctx context.Context,
	actionName string,
	actions []string,
	targetPoint image.Point,
	modifiers action.Modifiers,
) ipc.Response {
	for actionIdx, a := range actions {
		trimmed := strings.TrimSpace(a)
		if trimmed == "" {
			continue
		}

		// Pause so the OS click counter (about 500ms) sees a multi click.
		if actionIdx > 0 {
			time.Sleep(interActionDelay)
		}

		performErr := c.ActionService.PerformActionAtPoint(
			ctx,
			trimmed,
			targetPoint,
			modifiers,
		)
		if performErr != nil {
			c.Logger.Debug("Failed to perform action in chain",
				zap.Error(performErr),
				zap.String("action", trimmed))

			return failAction("failed to perform action in chain: " + performErr.Error())
		}
	}

	return succeed(actionName + " performed")
}
