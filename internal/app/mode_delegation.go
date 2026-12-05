package app

import (
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/modecmd"
)

// ActivateMode activates the specified mode with no flags, which is all a
// systray entry has to say. It returns the reason the mode refused to open, so
// the tray can show it the way the CLI does.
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
