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

// handleSnapAction moves the cursor to the nearest element hints would label,
// or the next one in --direction, within the active mode's region. The reply
// says where it landed.
//
// Finding nothing is a plain failure, so the rest of a binding still runs (in
// a grid the click hits the grid's selection). Use --bail-on-error to stop. A
// snap dropped by a mode key during the scan returns a chain bail.
func (h *ActionsHandler) handleSnapAction(
	ctx context.Context,
	parsed parsedActionArgs,
) ipc.Response {
	opts, refusal := snapOptions(parsed)
	if refusal != nil {
		return *refusal
	}

	if h.modesHandler == nil {
		return failAction(msgModesHandlerNotAvailable)
	}

	target, err := h.modesHandler.Snap(ctx, opts)
	if err != nil {
		h.logger.Debug("Snap moved nothing", zap.Error(err))

		code := ipc.CodeActionFailed

		switch {
		case derrors.IsCode(err, derrors.CodeContextCanceled):
			code = ipc.CodeChainBail
		case derrors.IsNotSupported(err):
			code = ipc.CodeNotSupported
		}

		return ipc.Response{Success: false, Message: "snap: " + err.Error(), Code: code}
	}

	bounds := target.Element.Bounds()

	return ipc.Response{
		Success: true,
		Message: "snap performed",
		Code:    ipc.CodeOK,
		Data: ipc.SnapData{
			X:      target.Point.X,
			Y:      target.Point.Y,
			Role:   roleEntry(target.Element.Role()),
			Source: string(target.Element.Source()),
			Bounds: ipc.SnapBounds{
				X:      bounds.Min.X,
				Y:      bounds.Min.Y,
				Width:  bounds.Dx(),
				Height: bounds.Dy(),
			},
		},
	}
}

// snapOptions reads a snap request's flags and refuses bad values.
func snapOptions(parsed parsedActionArgs) (modes.SnapOptions, *ipc.Response) {
	opts := modes.SnapOptions{
		Roles: parsed.roles,
		Text:  parsed.texts,
		Bare:  parsed.useBare,
	}

	if parsed.strategy != "" {
		strategy, err := modecmd.ParseStrategy(parsed.strategy)
		if err != nil {
			refusal := refuseAction(valueMessage(modecmd.FlagStrategy))

			return opts, &refusal
		}

		opts.Strategy = strategy
	}

	if parsed.hasDirection {
		direction, err := domain.ParseDirection(parsed.directionStr)
		if err != nil {
			refusal := refuseAction(derrors.Message(err))

			return opts, &refusal
		}

		opts.Direction, opts.Directed = direction, true
	}

	return opts, nil
}
