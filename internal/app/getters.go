package app

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/components/grid"
	"github.com/y3owk1n/neru/v2/internal/app/components/hints"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/event"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// configSnapshot returns the current config under a read lock. Use one
// snapshot per operation so a reload can't change it partway.
func (a *App) configSnapshot() *config.Config {
	a.configMu.RLock()
	cfg := a.config
	a.configMu.RUnlock()

	return cfg
}

// SetEnabled pauses or resumes Neru. Pausing exits the open mode and
// unregisters global hotkeys immediately. Resuming registers them again.
func (a *App) SetEnabled(enabled bool) {
	a.enabledMu.Lock()
	defer a.enabledMu.Unlock()

	a.setEnabledLocked(enabled)
}

// IsEnabled returns the enabled state of the application.
func (a *App) IsEnabled() bool {
	return a.appState.IsEnabled()
}

// ToggleEnabled toggles the enabled state atomically under enabledMu.
func (a *App) ToggleEnabled() {
	a.enabledMu.Lock()
	defer a.enabledMu.Unlock()

	a.setEnabledLocked(!a.appState.IsEnabled())
}

// setEnabledLocked applies a pause or resume and publishes it if anything
// changed. Caller holds enabledMu.
//
// Resume is published before it applies and pause after, so mode events fall
// between them. Resume publishes under the state lock, so a `neru watch`
// snapshot that sees it also sees Neru enabled.
func (a *App) setEnabledLocked(enabled bool) {
	changed := a.appState.IsEnabled() != enabled

	if changed && enabled {
		a.appState.SetEnabledAnnounced(enabled, func() {
			a.events.Publish(event.Event{Name: event.Enable})
		})
	} else {
		a.appState.SetEnabled(enabled)
	}

	a.applyEnabled(enabled)

	if changed && !enabled {
		a.events.Publish(event.Event{Name: event.Disable})
	}
}

// Events is the bus every lifecycle event is published on.
func (a *App) Events() *event.Bus {
	return a.events
}

// applyEnabled tells the mode handler and hotkey binder about an enabled
// change. Don't hold the handler's lock, since ExitMode takes it.
func (a *App) applyEnabled(enabled bool) {
	if !enabled && a.modes != nil {
		a.modes.ExitMode()
	}

	if a.hotkeys != nil {
		a.hotkeys.RefreshFor("")
	}
}

// ModeEnabled reports whether the config enables mode. Modes with no enabled
// switch, such as scroll, always are.
func (a *App) ModeEnabled(mode Mode) bool {
	cfg := a.configSnapshot()

	return cfg != nil && cfg.ModeEnabled(domain.ModeString(mode))
}

// Config returns the application configuration.
func (a *App) Config() *config.Config {
	return a.configSnapshot()
}

// Logger returns the application logger.
func (a *App) Logger() *zap.Logger {
	return a.logger
}

// HintsContext returns the hints context.
func (a *App) HintsContext() *hints.Context {
	if a.hintsComponent == nil {
		return nil
	}

	return a.hintsComponent.Context
}

// GetConfigPath returns the config path.
func (a *App) GetConfigPath() string {
	a.configMu.RLock()
	p := a.ConfigPath
	a.configMu.RUnlock()

	return p
}

// GridContext returns the grid context.
func (a *App) GridContext() *grid.Context {
	if a.gridComponent == nil {
		return nil
	}

	return a.gridComponent.Context
}

// EventTap returns the event tap.
func (a *App) EventTap() ports.EventTapPort { return a.eventTap }

// CurrentMode returns the current mode.
func (a *App) CurrentMode() Mode { return a.appState.CurrentMode() }

// GetSystrayComponent returns the systray component.
func (a *App) GetSystrayComponent() SystrayComponent {
	return a.systrayComponent
}

// OnEnabledStateChanged registers a callback for enabled state changes and
// returns its subscription ID.
func (a *App) OnEnabledStateChanged(callback func(bool)) uint64 {
	return a.appState.OnEnabledStateChanged(callback)
}

// OffEnabledStateChanged unsubscribes a callback by ID.
func (a *App) OffEnabledStateChanged(id uint64) {
	a.appState.OffEnabledStateChanged(id)
}

// IsOverlayHiddenForScreenShare returns whether the overlay is hidden from screen sharing.
func (a *App) IsOverlayHiddenForScreenShare() bool {
	return a.appState.IsHiddenForScreenShare()
}

// SetOverlayHiddenForScreenShare sets whether the overlay hides from screen
// sharing. Stays visible where the platform can't hide it.
func (a *App) SetOverlayHiddenForScreenShare(hide bool) {
	a.appState.SetHiddenForScreenShare(hide && config.HidesFromScreenShareHere())
}

// ToggleOverlayHiddenForScreenShare toggles the screen share hidden state. A
// no-op where the platform can't hide the overlay.
func (a *App) ToggleOverlayHiddenForScreenShare() bool {
	if !config.HidesFromScreenShareHere() {
		return a.appState.IsHiddenForScreenShare()
	}

	return a.appState.ToggleHiddenForScreenShare()
}

// OnScreenShareStateChanged registers a callback for screen share state
// changes.
func (a *App) OnScreenShareStateChanged(callback func(bool)) uint64 {
	return a.appState.OnScreenShareStateChanged(callback)
}

// OffScreenShareStateChanged unsubscribes a callback by ID.
func (a *App) OffScreenShareStateChanged(id uint64) {
	a.appState.OffScreenShareStateChanged(id)
}

// IsScrollInverted returns whether scroll direction inversion is enabled.
func (a *App) IsScrollInverted() bool {
	return a.appState.IsScrollInverted()
}

// SetScrollInverted sets whether scroll direction inversion is enabled.
func (a *App) SetScrollInverted(inverted bool) {
	a.appState.SetScrollInverted(inverted)
	a.syncScrollInvertToService(inverted)
}

// ToggleScrollInvert toggles scroll inversion and returns the new state.
func (a *App) ToggleScrollInvert() bool {
	newState := a.appState.ToggleScrollInverted()
	a.syncScrollInvertToService(newState)

	return newState
}

// OnScrollInvertStateChanged registers a callback for scroll invert changes.
func (a *App) OnScrollInvertStateChanged(callback func(bool)) uint64 {
	return a.appState.OnScrollInvertStateChanged(callback)
}

// OffScrollInvertStateChanged unsubscribes a callback by ID.
func (a *App) OffScrollInvertStateChanged(id uint64) {
	a.appState.OffScrollInvertStateChanged(id)
}

// syncScrollInvertToService pushes the scroll invert state to the scroll
// service.
func (a *App) syncScrollInvertToService(inverted bool) {
	if a.scrollService != nil {
		a.scrollService.SetInvertScroll(inverted)
	}
}
