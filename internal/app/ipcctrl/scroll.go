package ipcctrl

import (
	"context"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/domain"
)

func (c *Controller) handleToggleScrollInvert(
	_ context.Context,
	cmd ipc.Command,
) ipc.Response {
	desired, errResponse := parseToggleState(domain.CommandToggleScrollInvert, cmd.Args)
	if errResponse != nil {
		return *errResponse
	}

	newState := applyToggleState(
		desired,
		// Atomic toggle, no check then act race.
		c.AppState.ToggleScrollInverted,
		c.AppState.SetScrollInverted,
	)

	if c.ScrollService != nil {
		c.ScrollService.SetInvertScroll(newState)
	}

	status := "off"
	if newState {
		status = "on"
	}

	return ipc.Response{
		Success: true,
		Message: "scroll invert: " + status,
		Code:    ipc.CodeOK,
		Data:    ipc.ScrollInvertData{Inverted: newState},
	}
}
