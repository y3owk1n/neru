package app

import (
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
)

// ActivateMode activates mode with no flags, for the systray. It returns why
// the mode refused to open, so the tray can show it like the CLI does.
func (a *App) ActivateMode(mode Mode) error {
	enabled, refusal := a.modes.ActivateEnabledMode(modecmd.Activation{Mode: mode})
	if !enabled {
		return derrors.New(derrors.CodeInvalidInput,
			domain.ModeString(mode)+" mode is disabled in the configuration")
	}

	return refusal
}

// ExitMode exits the current mode.
func (a *App) ExitMode() { a.modes.ExitMode() }

// SetModeHints switches the application to hints mode.
func (a *App) SetModeHints() { a.modes.SetModeHints() }

// SetModeGrid switches the application to grid mode.
func (a *App) SetModeGrid() { a.modes.SetModeGrid() }

// SetModeRecursiveGrid switches the application to recursive-grid mode.
func (a *App) SetModeRecursiveGrid() { a.modes.SetModeRecursiveGrid() }

// SetModeScroll switches the application to scroll mode.
func (a *App) SetModeScroll() { a.modes.SetModeScroll() }

// SetModeIdle switches the application to idle mode.
func (a *App) SetModeIdle() { a.modes.SetModeIdle() }

// HandleKeyPress delegates key press handling to the mode handler.
func (a *App) HandleKeyPress(key string) {
	a.modes.HandleKeyPress(key)
}

// HandleTypedKeyPress is HandleKeyPress with the character the key types.
func (a *App) HandleTypedKeyPress(key, text string) {
	a.modes.HandleTypedKeyPress(key, text)
}
