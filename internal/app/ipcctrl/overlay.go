package ipcctrl

import (
	"context"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
)

func (c *Controller) handleToggleScreenShare(
	_ context.Context,
	cmd ipc.Command,
) ipc.Response {
	refusal := c.screenShareRefusal()
	if refusal != nil {
		return *refusal
	}

	desired, errResponse := parseToggleState(domain.CommandToggleScreenShare, cmd.Args)
	if errResponse != nil {
		return *errResponse
	}

	// --state matches the reported field, so "on" means hidden.
	newState := applyToggleState(
		desired,
		// Atomic toggle, no check then act race.
		c.AppState.ToggleHiddenForScreenShare,
		c.AppState.SetHiddenForScreenShare,
	)

	status := "visible"
	if newState {
		status = "hidden"
	}

	return ipc.Response{
		Success: true,
		Message: "screen share visibility: " + status,
		Code:    ipc.CodeOK,
		Data:    ipc.ScreenShareData{Hidden: newState},
	}
}

// screenShareRefusal refuses toggle-screen-share on platforms where hiding
// does nothing.
func (c *Controller) screenShareRefusal() *ipc.Response {
	platform, known := c.platform()
	if known && config.HidesFromScreenShare(platform) {
		return nil
	}

	where := string(platform)
	if !known {
		where = "this platform"
	}

	return new(
		failWith(
			ipc.CodeNotSupported,
			domain.CommandToggleScreenShare+" does nothing on "+where+": "+
				config.ScreenShareHideNote,
		),
	)
}
