package ipcctrl

import (
	"context"
	"image"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/app/services"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

// handleScrollAction dispatches a scroll sub-action (scroll_up, page_down, etc.)
// to the ScrollService.
func (c *Controller) handleScrollAction(
	ctx context.Context,
	actionName string,
	parsed parsedActionArgs,
) ipc.Response {
	if c.ScrollService == nil {
		return failAction("scroll service not available")
	}

	// Scroll skips performTargetedAction, so validate here.
	flagErrResp := validateActionFlags(actionName, parsed)
	if flagErrResp != nil {
		return *flagErrResp
	}

	modifiers, modErr := action.ParseModifiers(parsed.modifierStr)
	if modErr != nil {
		return refuseAction(modErr.Error())
	}

	// Sticky modifiers apply to scrolls like clicks, so sticky cmd zooms. The
	// physically held chord is kept off the event by the backend.
	if c.Modes != nil {
		modifiers |= c.Modes.StickyModifiers()
	}

	direction, amount, ok := scrollActionMapping(actionName)
	if !ok {
		return refuseAction("unknown scroll action: " + actionName)
	}

	targetsSelection := parsed.useSelection

	targetPoint := image.Point{}
	if parsed.useSelection {
		var pointErrResp *ipc.Response

		targetPoint, pointErrResp = c.resolveSelectionPoint()
		if pointErrResp != nil {
			return *pointErrResp
		}
	} else if !parsed.useBare {
		if selectionPoint, ok := c.currentSelectionPoint(); ok {
			targetPoint = selectionPoint
			targetsSelection = true
		}
	}

	if targetsSelection {
		if c.ActionService == nil {
			return failAction(msgActionServiceNotAvailable)
		}

		moveErr := c.ActionService.MoveCursorToPointAndWait(ctx, targetPoint)
		if moveErr != nil {
			c.Logger.Debug("Failed to move cursor to scroll target", zap.Error(moveErr))

			return failAction("failed to perform scroll action: " + moveErr.Error())
		}
	}

	scrollErr := c.ScrollService.Scroll(ctx, direction, amount, parsed.stepsOverride, modifiers)
	if scrollErr != nil {
		c.Logger.Debug("Scroll action failed", zap.Error(scrollErr),
			zap.String("action", actionName))

		// Report an unholdable modifier as not supported, so the user knows the
		// config is fine.
		code := ipc.CodeActionFailed
		if derrors.IsNotSupported(scrollErr) {
			code = ipc.CodeNotSupported
		}

		return failWith(code, "failed to perform scroll action: "+scrollErr.Error())
	}

	// The scroll moved content under the hint labels. Auto-refresh rescans
	// once it stops. A no-op outside hints.
	if c.Modes != nil {
		c.Modes.NoteUIChange()
	}

	return succeed(actionName + " performed")
}

// scrollActionMapping returns the direction, default amount, and validity for a scroll action name.
func scrollActionMapping(name string) (services.ScrollDirection, services.ScrollAmount, bool) {
	switch name {
	case string(action.NameScrollUp):
		return services.ScrollDirectionUp, services.ScrollAmountChar, true
	case string(action.NameScrollDown):
		return services.ScrollDirectionDown, services.ScrollAmountChar, true
	case string(action.NameScrollLeft):
		return services.ScrollDirectionLeft, services.ScrollAmountChar, true
	case string(action.NameScrollRight):
		return services.ScrollDirectionRight, services.ScrollAmountChar, true
	case string(action.NameGoTop):
		return services.ScrollDirectionUp, services.ScrollAmountEnd, true
	case string(action.NameGoBottom):
		return services.ScrollDirectionDown, services.ScrollAmountEnd, true
	case string(action.NamePageUp):
		return services.ScrollDirectionUp, services.ScrollAmountHalfPage, true
	case string(action.NamePageDown):
		return services.ScrollDirectionDown, services.ScrollAmountHalfPage, true
	default:
		return 0, 0, false
	}
}
