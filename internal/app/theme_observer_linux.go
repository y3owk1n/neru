//go:build linux

package app

import (
	"context"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/linux"
)

const (
	portalSignalBuffer    = 8
	portalSignalInterface = "org.freedesktop.portal.Settings"
	portalSignalMember    = "SettingChanged"
	portalSettingsNS      = "org.freedesktop.appearance"
	portalSettingsKey     = "color-scheme"
	colorSchemeDark       = 1

	pollFallbackInterval = 5 * time.Second
	minSignalBodyLength  = 3

	// themeBusDialTimeout caps the session bus dial so a hung bus can't stall
	// startup. Polling takes over on timeout.
	themeBusDialTimeout = 2 * time.Second
)

// setupThemeObserver listens for xdg-desktop-portal SettingChanged and
// refreshes theme-aware styles when the color scheme changes. Falls back to
// polling if the bus fails or times out.
//
// Teardown state lives on the App so test instances don't share it.
func (a *App) setupThemeObserver() {
	stopChan := make(chan struct{})
	waitGroup := &sync.WaitGroup{}

	// Set once the signal path is up. Stays nil when polling.
	var dbusClose func() error

	a.observerMu.Lock()

	a.themeObserverStop = func() {
		close(stopChan)

		if dbusClose != nil {
			_ = dbusClose()
		}

		waitGroup.Wait()
	}

	a.observerMu.Unlock()

	dialCtx, cancelDial := context.WithTimeout(a.ctx, themeBusDialTimeout)
	defer cancelDial()

	conn, err := linux.ConnectSessionBus(dialCtx)
	if err != nil {
		a.logger.Warn("D-Bus unavailable, falling back to polling for theme changes",
			zap.Error(err))

		isDark := a.systemPort != nil && a.systemPort.IsDarkMode()

		waitGroup.Go(func() { a.pollThemeChanges(stopChan, isDark) })

		return
	}

	err = conn.AddMatchSignal(
		dbus.WithMatchInterface(portalSignalInterface),
		dbus.WithMatchMember(portalSignalMember),
	)
	if err != nil {
		a.logger.Warn("Failed to subscribe to portal theme signals, falling back to polling",
			zap.Error(err))

		_ = conn.Close()

		isDark := a.systemPort != nil && a.systemPort.IsDarkMode()

		waitGroup.Go(func() { a.pollThemeChanges(stopChan, isDark) })

		return
	}

	signalCh := make(chan *dbus.Signal, portalSignalBuffer)
	conn.Signal(signalCh)
	dbusClose = conn.Close

	waitGroup.Go(func() {
		for {
			select {
			case <-stopChan:
				return
			case signal, ok := <-signalCh:
				if !ok {
					return
				}

				if len(signal.Body) < minSignalBodyLength {
					continue
				}

				ns, _ := signal.Body[0].(string)

				key, _ := signal.Body[1].(string)
				if ns != portalSettingsNS || key != portalSettingsKey {
					continue
				}

				variant, parsedOK := signal.Body[2].(dbus.Variant)
				if !parsedOK {
					continue
				}

				colorScheme, csOK := variant.Value().(uint32)
				if !csOK {
					continue
				}

				a.HandleThemeChange(colorScheme == colorSchemeDark)
			}
		}
	})
}

// pollThemeChanges calls HandleThemeChange when IsDarkMode flips. Used when
// the portal signal is unavailable.
func (a *App) pollThemeChanges(stopChan <-chan struct{}, lastIsDark bool) {
	ticker := time.NewTicker(pollFallbackInterval)
	defer ticker.Stop()

	for {
		select {
		case <-stopChan:
			return
		case <-ticker.C:
			if a.systemPort == nil {
				continue
			}

			currentIsDark := a.systemPort.IsDarkMode()
			if currentIsDark != lastIsDark {
				lastIsDark = currentIsDark
				a.HandleThemeChange(currentIsDark)
			}
		}
	}
}
