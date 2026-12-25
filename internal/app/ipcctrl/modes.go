package ipcctrl

import (
	"context"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
)

// activationMessages is what `neru <mode>` prints once the mode is entered.
// Kept stable for shell scripts. IPC clients branch on the response code
// (docs/reference/ipc.md, Compatibility).
var activationMessages = map[domain.Mode]string{
	domain.ModeHints:         "hints mode activated",
	domain.ModeGrid:          "grid mode activated",
	domain.ModeRecursiveGrid: "recursive-grid mode activated",
	domain.ModeBisect:        "bisect mode activated",
	domain.ModeScroll:        "scroll mode activated",
	domain.ModeMonitorSelect: "monitor_select mode activated",
	domain.ModeIdle:          "idle mode activated",
	domain.ModeCustom:        "custom mode activated",
	domain.ModeVim:           "vim mode activated",
}

// activationHandler enters the mode a command names. One handler serves every
// mode, since flag rules live in the grammar.
func (c *Controller) activationHandler(
	mode domain.Mode,
	activated string,
) func(context.Context, ipc.Command) ipc.Response {
	return func(_ context.Context, cmd ipc.Command) ipc.Response {
		if c.Modes == nil {
			return c.modesUnavailableResponse()
		}

		activation, err := modecmd.Parse(mode, cmd.Args)
		if err != nil {
			return refusalFor(err)
		}

		// Check the config declares the name here, since the activation can't
		// report back.
		if mode == domain.ModeCustom && !c.Modes.DeclaresMode(activation.Name) {
			return refusalFor(modecmd.NotDeclared(activation.Name))
		}

		enabled, refusal := c.Modes.ActivateEnabledMode(activation)
		if !enabled {
			return failWith(
				ipc.CodeModeDisabled,
				domain.ModeString(mode)+" mode is disabled in the configuration",
			)
		}

		if refusal != nil {
			return refusalFor(refusal)
		}

		return succeed(activated)
	}
}

// refusalFor builds the reply to a grammar error. The message leaves out the
// domain code, which goes in the response's Code field.
func refusalFor(err error) ipc.Response {
	message := derrors.Message(err)

	code := ipc.CodeActionFailed

	switch {
	case derrors.IsCode(err, derrors.CodeInvalidInput):
		code = ipc.CodeInvalidInput
	case derrors.IsNotSupported(err):
		code = ipc.CodeNotSupported
	}

	return failWith(code, message)
}

// modesUnavailableResponse is the reply when the modes handler isn't wired.
func (c *Controller) modesUnavailableResponse() ipc.Response {
	return failAction(msgModesHandlerNotAvailable)
}

func (c *Controller) handleToggleCursorFollowSelection(
	_ context.Context,
	cmd ipc.Command,
) ipc.Response {
	if c.Modes == nil {
		return c.modesUnavailableResponse()
	}

	desired, errResponse := parseToggleState(
		domain.CommandToggleCursorFollowSelection,
		cmd.Args,
	)
	if errResponse != nil {
		return *errResponse
	}

	// The setting belongs to the mode session, so with no mode running there's
	// nothing to set, even with --state.
	enabled, ok := applyToggleStateWithResult(
		desired,
		c.Modes.ToggleCursorFollowSelection,
		c.Modes.SetCursorFollowSelection,
	)
	if !ok {
		return refuseAction(
			"toggle-cursor-follow-selection is only available in hints, grid, recursive_grid, and bisect modes",
		)
	}

	state := "disabled"
	if enabled {
		state = "enabled"
	}

	return ipc.Response{
		Success: true,
		Message: "cursor_follow_selection " + state,
		Code:    ipc.CodeOK,
		Data:    ipc.FollowSelectionData{Following: enabled},
	}
}
