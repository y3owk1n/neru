package ipcctrl

import (
	"context"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/ipc"
	"github.com/y3owk1n/neru/internal/app/modes"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/modecmd"
)

// ModesHandler activates and exits modes on request. It passes the parsed
// activation to the mode handler unchanged. The grammar lives in
// internal/domain/modecmd, shared with the CLI and config validator.
type ModesHandler struct {
	modes  *modes.Handler
	logger *zap.Logger
}

// NewModesHandler creates a new mode command handler.
func NewModesHandler(modes *modes.Handler, logger *zap.Logger) *ModesHandler {
	return &ModesHandler{
		modes:  modes,
		logger: logger,
	}
}

// RegisterHandlers registers mode command handlers.
func (h *ModesHandler) RegisterHandlers(
	handlers map[string]func(context.Context, ipc.Command) ipc.Response,
) {
	for mode, activated := range activationMessages {
		handlers[domain.ModeString(mode)] = h.activationHandler(mode, activated)
	}

	handlers[domain.CommandQueryHints] = h.handleQueryHints
	handlers[domain.CommandToggleCursorFollowSelection] = h.handleToggleCursorFollowSelection
}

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
func (h *ModesHandler) activationHandler(
	mode domain.Mode,
	activated string,
) func(context.Context, ipc.Command) ipc.Response {
	return func(_ context.Context, cmd ipc.Command) ipc.Response {
		if h.modes == nil {
			return h.modesUnavailableResponse()
		}

		activation, err := modecmd.Parse(mode, cmd.Args)
		if err != nil {
			return refusalFor(err)
		}

		// Check the config declares the name here, since the activation can't
		// report back.
		if mode == domain.ModeCustom && !h.modes.DeclaresMode(activation.Name) {
			return refusalFor(modecmd.NotDeclared(activation.Name))
		}

		enabled, refusal := h.modes.ActivateEnabledMode(activation)
		if !enabled {
			return ipc.Response{
				Success: false,
				Message: domain.ModeString(mode) + " mode is disabled in the configuration",
				Code:    ipc.CodeModeDisabled,
			}
		}

		if refusal != nil {
			return refusalFor(refusal)
		}

		return ipc.Response{Success: true, Message: activated, Code: ipc.CodeOK}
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

	return ipc.Response{Success: false, Message: message, Code: code}
}

// modesUnavailableResponse is the reply when the modes handler isn't wired.
func (h *ModesHandler) modesUnavailableResponse() ipc.Response {
	return ipc.Response{
		Success: false,
		Message: msgModesHandlerNotAvailable,
		Code:    ipc.CodeActionFailed,
	}
}

func (h *ModesHandler) handleToggleCursorFollowSelection(
	_ context.Context,
	cmd ipc.Command,
) ipc.Response {
	if h.modes == nil {
		return h.modesUnavailableResponse()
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
		h.modes.ToggleCursorFollowSelection,
		h.modes.SetCursorFollowSelection,
	)
	if !ok {
		return ipc.Response{
			Success: false,
			Message: "toggle-cursor-follow-selection is only available in hints, grid, recursive_grid, and bisect modes",
			Code:    ipc.CodeInvalidInput,
		}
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
