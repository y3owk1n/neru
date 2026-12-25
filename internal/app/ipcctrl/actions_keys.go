package ipcctrl

import (
	"context"
	"fmt"
	"strings"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/bisect"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
)

func (c *Controller) handleFeedAction(
	ctx context.Context,
	args []string,
) ipc.Response {
	if len(args) == 0 {
		return refuseAction(
			"feed requires at least one key (e.g., action feed o, action feed ctrl+c)",
		)
	}

	// --mode arrives here from hotkey action strings. Cobra strips it on the CLI.
	if args[0] == "--mode" {
		return c.handleFeedToModeAction(args[1:])
	}

	keys := make([]string, 0, len(args))
	for _, arg := range args {
		key := strings.TrimSpace(arg)
		if key == "" {
			return refuseAction("feed keys cannot be empty")
		}

		keys = append(keys, key)
	}

	c.Logger.Debug("Feeding keys via IPC", zap.Int("key_count", len(keys)))

	for index, key := range keys {
		err := c.KeyFeed.Feed(ctx, key)
		if err != nil {
			code := ipc.CodeActionFailed
			if derrors.IsCode(err, derrors.CodeInvalidInput) {
				code = ipc.CodeInvalidInput
			}

			// Fed keys are a keystream. Log neither the key nor the error, which
			// can quote it.
			c.Logger.Debug("Failed to feed key", zap.Int("index", index))

			return failWith(code, fmt.Sprintf("failed to feed key %s: %s", key, err.Error()))
		}
	}

	return succeed("feed performed")
}

func (c *Controller) handleFeedToModeAction(args []string) ipc.Response {
	if len(args) == 0 {
		return refuseAction(
			"feed-mode requires at least one key (e.g., action feed --mode o, action feed --mode ctrl+c)",
		)
	}

	if c.Modes == nil {
		return failAction(msgModesHandlerNotAvailable)
	}

	keys := make([]string, 0, len(args))
	for _, arg := range args {
		key := strings.TrimSpace(arg)
		if key == "" {
			return refuseAction("feed-mode keys cannot be empty")
		}

		keys = append(keys, key)
	}

	c.Logger.Debug("Feeding keys to mode system", zap.Int("key_count", len(keys)))

	for _, key := range keys {
		normalized := keyvocab.CanonicalHotkeyForPlatform(key)
		if normalized == "" {
			return refuseAction(fmt.Sprintf("invalid key: %q", key))
		}

		c.Modes.HandleFedKeyPress(normalized)
	}

	return succeed("feed-mode performed")
}

func (c *Controller) handleBackspaceAction() ipc.Response {
	if c.Modes == nil {
		return failAction(msgModesHandlerNotAvailable)
	}

	c.Modes.BackspaceCurrentMode()

	return succeed("mode backspace")
}

// handleBisectAction keeps the half or quadrant of the bisect region the
// action names, --count times over as one press.
func (c *Controller) handleBisectAction(parsed parsedActionArgs) ipc.Response {
	if !parsed.hasDirection {
		return refuseAction(
			"bisect requires --direction (" + strings.Join(bisect.CutNames, ", ") + ")",
		)
	}

	cut, cutErr := bisect.ParseCut(parsed.directionStr)
	if cutErr != nil {
		return refuseAction(cutErr.Error())
	}

	if c.Modes == nil {
		return failAction(msgModesHandlerNotAvailable)
	}

	count := 1
	if parsed.hasCount {
		count = parsed.countVal
	}

	c.Modes.BisectCurrentMode(cut, count)

	return succeed("bisect " + cut.String())
}

// handleMoveCellAction slides the active mode's selection to a neighboring
// cell on the same layer.
func (c *Controller) handleMoveCellAction(parsed parsedActionArgs) ipc.Response {
	if !parsed.hasDirection {
		return refuseAction("move_cell requires --direction (left, right, up, or down)")
	}

	direction, dirErr := domain.ParseDirection(parsed.directionStr)
	if dirErr != nil {
		return refuseAction(dirErr.Error())
	}

	if c.Modes == nil {
		return failAction(msgModesHandlerNotAvailable)
	}

	count := 1
	if parsed.hasCount {
		count = parsed.countVal
	}

	c.Modes.MoveCellCurrentMode(direction, count)

	return succeed("mode cell move " + direction.String())
}

// handleCycleHintAction cycles through visible hints in hints mode.
func (c *Controller) handleCycleHintAction(
	ctx context.Context,
	parsed parsedActionArgs,
) ipc.Response {
	if c.Modes == nil {
		return failAction(msgModesHandlerNotAvailable)
	}

	c.Logger.Debug("Cycling hints via IPC",
		zap.Bool("backward", parsed.useBackward),
	)

	err := c.Modes.CycleHint(ctx, parsed.useBackward, false)
	if err != nil {
		c.Logger.Debug("Failed to cycle hints", zap.Error(err))

		return failAction("failed to cycle hints: " + err.Error())
	}

	return succeed("cycle_hint performed")
}

// handleRefreshHintsAction rescans the open hints session with its flags.
func (c *Controller) handleRefreshHintsAction() ipc.Response {
	if c.Modes == nil {
		return failAction(msgModesHandlerNotAvailable)
	}

	err := c.Modes.RefreshHints()
	if err != nil {
		c.Logger.Debug("Failed to refresh hints", zap.Error(err))

		return failAction("failed to refresh hints: " + err.Error())
	}

	return succeed("refresh_hints performed")
}

// handleSessionAction runs the open hints session's --action at the cursor. In
// a copy_text session it copies the hint's text like copy_text.
func (c *Controller) handleSessionAction(ctx context.Context) ipc.Response {
	if c.Modes == nil {
		return failAction(msgModesHandlerNotAvailable)
	}

	text, copyText, err := c.Modes.SessionAction(ctx)
	if copyText {
		return c.copyTextResponse(ctx, text, err)
	}

	if err != nil {
		c.Logger.Debug("Failed to run the session action", zap.Error(err))

		return failAction("failed to run the session action: " + err.Error())
	}

	return succeed("session_action performed")
}

// handleCopyTextAction copies the last selected hint's text. It writes the
// clipboard after the mode handler's lock is released, so a slow clipboard
// tool doesn't block key handling.
func (c *Controller) handleCopyTextAction(ctx context.Context) ipc.Response {
	if c.Modes == nil {
		return failAction(msgModesHandlerNotAvailable)
	}

	text, err := c.Modes.HintTextToCopy(ctx)

	return c.copyTextResponse(ctx, text, err)
}

// copyTextResponse writes text to the clipboard, or reports err from reading
// it, for copy_text and for session_action in a copy_text session.
func (c *Controller) copyTextResponse(
	ctx context.Context,
	text string,
	err error,
) ipc.Response {
	if err != nil {
		code := ipc.CodeActionFailed
		if derrors.IsCode(err, derrors.CodeInvalidInput) {
			code = ipc.CodeInvalidInput
		}

		return failWith(code, "failed to copy text: "+derrors.Message(err))
	}

	err = c.Clipboard.WriteText(ctx, text)
	if err != nil {
		c.Logger.Debug("Failed to write the clipboard", zap.Error(err))

		code := ipc.CodeActionFailed
		if derrors.IsNotSupported(err) {
			code = ipc.CodeNotSupported
		}

		return failWith(code, "failed to copy text: "+derrors.Message(err))
	}

	return succeed("copy_text performed")
}

// handleSearchHintsAction activates text search in hints mode.
func (c *Controller) handleSearchHintsAction(parsed parsedActionArgs) ipc.Response {
	if c.Modes == nil {
		return failAction(msgModesHandlerNotAvailable)
	}

	err := c.Modes.StartHintSearch(parsed.confirmOnLabel)
	if err != nil {
		c.Logger.Debug("Failed to start hint search", zap.Error(err))

		return failAction("failed to start hint search: " + err.Error())
	}

	return succeed("search_hints activated")
}
