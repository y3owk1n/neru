// Config set and reset handlers. Reads and status live in info.go, health in
// info_health.go.

package ipcctrl

import (
	"context"
	"fmt"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/config/loader"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

func (c *Controller) handleConfigSet(ctx context.Context, cmd ipc.Command) ipc.Response {
	if len(cmd.Args) < minConfigSetArgs {
		return refuseAction("config-set requires key and value arguments")
	}

	key := cmd.Args[0]
	value := cmd.Args[1]
	noReload := len(cmd.Args) > minConfigSetArgs && cmd.Args[minConfigSetArgs] == "--no-reload"

	if noReload {
		// Update and persist without touching hotkeys or the mode, for
		// batching. The caller runs "neru config reload" after.
		return c.handleConfigSetNoReload(ctx, key, value)
	}

	// The app callback reconfigures components and hotkeys.
	if c.SetConfigField != nil {
		err := c.SetConfigField(ctx, key, value)
		if err != nil {
			return fieldChangeFailedResponse(err)
		}

		return succeed(fmt.Sprintf("config %s set to %q", key, value))
	}

	// No callback (tests). In-memory only.
	return c.handleConfigSetInMemory(ctx, key, value)
}

// handleConfigSetNoReload updates the in-memory config and persists to the
// override file without triggering mode exit or hotkey re-registration.
func (c *Controller) handleConfigSetNoReload(
	_ context.Context,
	key, value string,
) ipc.Response {
	written := c.ConfigService.Written()
	if written == nil {
		return c.configNotAvailableResponse()
	}

	newCfg, newWritten, err := loader.ApplyFieldChange(written, key, value)
	if err != nil {
		return fieldChangeFailedResponse(err)
	}

	// Skip Validate() so dependent fields can change one at a time before
	// "neru config reload".
	c.ConfigService.Replace(newCfg, newWritten)
	c.configMu.Lock()
	c.config = newCfg
	c.configMu.Unlock()

	persistErr := c.ConfigService.SaveOverrideField(key, value)
	if persistErr != nil {
		return failAction("config set but failed to persist: " + persistErr.Error())
	}

	return succeed(fmt.Sprintf("config %s set to %q (reload required to apply)", key, value))
}

// handleConfigReset removes a field from the override file and reloads. With
// --no-reload it skips the reload so callers can batch resets.
func (c *Controller) handleConfigReset(ctx context.Context, cmd ipc.Command) ipc.Response {
	if len(cmd.Args) < 1 {
		return refuseAction("config-reset requires a key argument")
	}

	key := cmd.Args[0]
	noReload := len(cmd.Args) > 1 && cmd.Args[1] == "--no-reload"

	if loader.ConfigFieldType(key) == "unknown" {
		return refuseAction("unknown config field: " + key)
	}

	removeErr := c.ConfigService.RemoveOverrideField(key)
	if removeErr != nil {
		return failAction("failed to remove override: " + removeErr.Error())
	}

	if noReload {
		return succeed(fmt.Sprintf("config %s reset (reload required to apply)", key))
	}

	return c.handleReloadConfig(ctx, ipc.Command{})
}

// handleConfigSetInMemory updates the in-memory config without persisting.
// Used when no app callback is set (tests).
func (c *Controller) handleConfigSetInMemory(
	_ context.Context,
	key, value string,
) ipc.Response {
	written := c.ConfigService.Written()
	if written == nil {
		return c.configNotAvailableResponse()
	}

	newCfg, newWritten, err := loader.ApplyFieldChange(written, key, value)
	if err != nil {
		// Log only the copy failure. A bad key or value error quotes config
		// content, which stays out of the log.
		if derrors.IsCode(err, derrors.CodeSerializationFailed) {
			c.Logger.Debug("Failed to copy config for a field change",
				zap.String("key", key),
				zap.Error(err))
		}

		return fieldChangeFailedResponse(err)
	}

	updateErr := c.ConfigService.Update(newCfg, newWritten)
	if updateErr != nil {
		c.Logger.Debug("Failed to update config service", zap.Error(updateErr))

		return failAction("failed to apply config: " + updateErr.Error())
	}

	c.configMu.Lock()
	c.config = newCfg
	c.configMu.Unlock()

	return succeed(fmt.Sprintf("config %s set to %q", key, value))
}

// fieldChangeFailedResponse reports why a field change failed. A bad key or
// value is invalid input. A copy or save failure is an action failure.
func fieldChangeFailedResponse(err error) ipc.Response {
	code := ipc.CodeInvalidInput
	if derrors.IsCode(err, derrors.CodeSerializationFailed) ||
		derrors.IsCode(err, derrors.CodeConfigIOFailed) {
		code = ipc.CodeActionFailed
	}

	return failWith(code, err.Error())
}

// configNotAvailableResponse returns the response for when the config is nil.
func (c *Controller) configNotAvailableResponse() ipc.Response {
	return failAction("config not available")
}
