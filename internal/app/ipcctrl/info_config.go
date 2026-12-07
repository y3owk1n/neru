// Config set and reset handlers. Reads and status live in info.go, health in
// info_health.go.

package ipcctrl

import (
	"context"
	"fmt"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/ipc"
	"github.com/y3owk1n/neru/internal/config/loader"
	"github.com/y3owk1n/neru/internal/derrors"
)

func (h *InfoHandler) handleConfigSet(ctx context.Context, cmd ipc.Command) ipc.Response {
	if len(cmd.Args) < minConfigSetArgs {
		return ipc.Response{
			Success: false,
			Message: "config-set requires key and value arguments",
			Code:    ipc.CodeInvalidInput,
		}
	}

	key := cmd.Args[0]
	value := cmd.Args[1]
	noReload := len(cmd.Args) > minConfigSetArgs && cmd.Args[minConfigSetArgs] == "--no-reload"

	if noReload {
		// Update and persist without touching hotkeys or the mode, for
		// batching. The caller runs "neru config reload" after.
		return h.handleConfigSetNoReload(ctx, key, value)
	}

	// The app callback reconfigures components and hotkeys.
	if h.setConfigField != nil {
		err := h.setConfigField(ctx, key, value)
		if err != nil {
			return fieldChangeFailedResponse(err)
		}

		return ipc.Response{
			Success: true,
			Message: fmt.Sprintf("config %s set to %q", key, value),
			Code:    ipc.CodeOK,
		}
	}

	// No callback (tests). In-memory only.
	return h.handleConfigSetInMemory(ctx, key, value)
}

// handleConfigSetNoReload updates the in-memory config and persists to the
// override file without triggering mode exit or hotkey re-registration.
func (h *InfoHandler) handleConfigSetNoReload(
	_ context.Context,
	key, value string,
) ipc.Response {
	written := h.configService.Written()
	if written == nil {
		return h.configNotAvailableResponse()
	}

	newCfg, newWritten, err := loader.ApplyFieldChange(written, key, value)
	if err != nil {
		return fieldChangeFailedResponse(err)
	}

	// Skip Validate() so dependent fields can change one at a time before
	// "neru config reload".
	h.configService.Replace(newCfg, newWritten)
	h.configMu.Lock()
	h.config = newCfg
	h.configMu.Unlock()

	persistErr := h.configService.SaveOverrideField(key, value)
	if persistErr != nil {
		return ipc.Response{
			Success: false,
			Message: "config set but failed to persist: " + persistErr.Error(),
			Code:    ipc.CodeActionFailed,
		}
	}

	return ipc.Response{
		Success: true,
		Message: fmt.Sprintf("config %s set to %q (reload required to apply)", key, value),
		Code:    ipc.CodeOK,
	}
}

// handleConfigReset removes a field from the override file and reloads. With
// --no-reload it skips the reload so callers can batch resets.
func (h *InfoHandler) handleConfigReset(ctx context.Context, cmd ipc.Command) ipc.Response {
	if len(cmd.Args) < 1 {
		return ipc.Response{
			Success: false,
			Message: "config-reset requires a key argument",
			Code:    ipc.CodeInvalidInput,
		}
	}

	key := cmd.Args[0]
	noReload := len(cmd.Args) > 1 && cmd.Args[1] == "--no-reload"

	if loader.ConfigFieldType(key) == "unknown" {
		return ipc.Response{
			Success: false,
			Message: "unknown config field: " + key,
			Code:    ipc.CodeInvalidInput,
		}
	}

	removeErr := h.configService.RemoveOverrideField(key)
	if removeErr != nil {
		return ipc.Response{
			Success: false,
			Message: "failed to remove override: " + removeErr.Error(),
			Code:    ipc.CodeActionFailed,
		}
	}

	if noReload {
		return ipc.Response{
			Success: true,
			Message: fmt.Sprintf("config %s reset (reload required to apply)", key),
			Code:    ipc.CodeOK,
		}
	}

	return h.handleReloadConfig(ctx, ipc.Command{})
}

// handleConfigSetInMemory updates the in-memory config without persisting.
// Used when no app callback is set (tests).
func (h *InfoHandler) handleConfigSetInMemory(
	_ context.Context,
	key, value string,
) ipc.Response {
	written := h.configService.Written()
	if written == nil {
		return h.configNotAvailableResponse()
	}

	newCfg, newWritten, err := loader.ApplyFieldChange(written, key, value)
	if err != nil {
		// Log only the copy failure. A bad key or value error quotes config
		// content, which stays out of the log.
		if derrors.IsCode(err, derrors.CodeSerializationFailed) {
			h.logger.Debug("Failed to copy config for a field change",
				zap.String("key", key),
				zap.Error(err))
		}

		return fieldChangeFailedResponse(err)
	}

	updateErr := h.configService.Update(newCfg, newWritten)
	if updateErr != nil {
		h.logger.Debug("Failed to update config service", zap.Error(updateErr))

		return ipc.Response{
			Success: false,
			Message: "failed to apply config: " + updateErr.Error(),
			Code:    ipc.CodeActionFailed,
		}
	}

	h.configMu.Lock()
	h.config = newCfg
	h.configMu.Unlock()

	return ipc.Response{
		Success: true,
		Message: fmt.Sprintf("config %s set to %q", key, value),
		Code:    ipc.CodeOK,
	}
}

// fieldChangeFailedResponse reports why a field change failed. A bad key or
// value is invalid input. A copy or save failure is an action failure.
func fieldChangeFailedResponse(err error) ipc.Response {
	code := ipc.CodeInvalidInput
	if derrors.IsCode(err, derrors.CodeSerializationFailed) ||
		derrors.IsCode(err, derrors.CodeConfigIOFailed) {
		code = ipc.CodeActionFailed
	}

	return ipc.Response{
		Success: false,
		Message: err.Error(),
		Code:    code,
	}
}

// configNotAvailableResponse returns the response for when the config is nil.
func (h *InfoHandler) configNotAvailableResponse() ipc.Response {
	return ipc.Response{
		Success: false,
		Message: "config not available",
		Code:    ipc.CodeActionFailed,
	}
}
