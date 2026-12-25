package ipcctrl

import (
	"context"
	"strings"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
)

func parseCSV(input string) []string {
	if input == "" {
		return nil
	}

	return strings.Split(input, ",")
}

func (c *Controller) handlePing(_ context.Context, _ ipc.Command) ipc.Response {
	return succeed("pong")
}

func (c *Controller) handleStart(_ context.Context, _ ipc.Command) ipc.Response {
	if c.AppState.IsEnabled() {
		c.Logger.Debug("Attempted to start neru when already running")

		return failWith(ipc.CodeAlreadyRunning, "neru is already running")
	}

	c.setEnabled(true)
	c.Logger.Info("Neru started")

	return succeed("neru started")
}

func (c *Controller) handleStop(_ context.Context, _ ipc.Command) ipc.Response {
	if !c.AppState.IsEnabled() {
		c.Logger.Debug("Attempted to stop neru when already stopped")

		return failWith(ipc.CodeNotRunning, "neru is already stopped")
	}

	c.setEnabled(false)

	c.Logger.Info("Neru stopped")

	return succeed("neru stopped")
}
