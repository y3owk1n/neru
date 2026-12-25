//go:build linux

package app

import (
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/ports"
)

const (
	sleepSignalBuffer = 8
	login1Interface   = "org.freedesktop.login1.Manager"
	login1Member      = "PrepareForSleep"
	// hibernateReinitDelay is how long after PrepareForSleep(true) a reinit
	// fires unless PrepareForSleep(false) cancels it.
	hibernateReinitDelay = 10 * time.Second
	// hotkeySleepRetries is how many hotkey reinit retries follow a wake.
	// evdev devices can take a few seconds to come back.
	hotkeySleepRetries = 10
)

// setupSleepObserver listens for logind's PrepareForSleep. On wake it
// reinitializes the evdev hotkey listener and libei session, which go stale
// across suspend. PrepareForSleep(true) also arms a delayed reinit, since
// systemd sends no resume signal after hibernation
// (https://github.com/systemd/systemd/issues/30666).
//
// Teardown state lives on the App so test instances don't share it.
func (a *App) setupSleepObserver() {
	stopChan := make(chan struct{})
	waitGroup := &sync.WaitGroup{}

	// Set once the signal path is up. Stays nil without a bus.
	var dbusClose func() error

	a.observerMu.Lock()

	a.sleepObserverStop = func() {
		close(stopChan)

		if dbusClose != nil {
			_ = dbusClose()
		}

		waitGroup.Wait()
	}

	a.observerMu.Unlock()

	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		a.logger.Warn(
			"D-Bus system bus unavailable, cannot listen for sleep/wake signals; "+
				"evdev hotkey listeners may fail after system suspend",
			zap.Error(err),
		)

		return
	}

	err = conn.AddMatchSignal(
		dbus.WithMatchInterface(login1Interface),
		dbus.WithMatchMember(login1Member),
	)
	if err != nil {
		a.logger.Warn("Failed to subscribe to logind sleep signals", zap.Error(err))

		_ = conn.Close()

		return
	}

	signalCh := make(chan *dbus.Signal, sleepSignalBuffer)
	conn.Signal(signalCh)
	dbusClose = conn.Close

	waitGroup.Go(func() {
		// Owned by this goroutine.
		var (
			hibernateReinitTimer *time.Timer
			hibernateTimerCh     <-chan time.Time
		)

		for {
			select {
			case <-stopChan:
				if hibernateReinitTimer != nil {
					hibernateReinitTimer.Stop()
				}

				return
			case <-hibernateTimerCh:
				hibernateTimerCh = nil
				hibernateReinitTimer = nil

				select {
				case <-stopChan:
					return
				default:
				}

				a.handleWakeFromSleep()
			case signal, chOpen := <-signalCh:
				if !chOpen {
					return
				}

				if len(signal.Body) < 1 {
					continue
				}

				preparing, ok := signal.Body[0].(bool)
				if !ok {
					continue
				}

				if preparing {
					if hibernateReinitTimer != nil {
						hibernateReinitTimer.Stop()
					}

					hibernateReinitTimer = time.NewTimer(hibernateReinitDelay)
					hibernateTimerCh = hibernateReinitTimer.C
				} else {
					if hibernateReinitTimer != nil {
						hibernateReinitTimer.Stop()

						hibernateTimerCh = nil
						hibernateReinitTimer = nil
					}

					a.handleWakeFromSleep()
				}
			}
		}
	})
}

// reinitializeHotkeysAfterSleep retries for longer (10 x 1s), since evdev
// devices can take seconds to come back after resume.
func (a *App) reinitializeHotkeysAfterSleep() {
	a.reinitializeHotkeysWithParams(hotkeySleepRetries, 1*time.Second)
}

func (a *App) reinitializeHotkeysWithParams(maxRetries int, retryDelay time.Duration) {
	a.ExitMode()

	needReregister := a.appState.HotkeysRegistered()
	if needReregister {
		a.hotkeys.Unregister()
	}

	if needReregister {
		healthy := false

		for attempt := 1; attempt <= maxRetries; attempt++ {
			a.hotkeys.RefreshFor("")

			hc, ok := a.hotkeyManager.(ports.HotkeyHealthReporter)
			if !ok || hc.HealthCheck() {
				healthy = true

				break
			}

			if attempt < maxRetries {
				a.logger.Debug(
					"Hotkey listener not healthy after reinitialization attempt; retrying",
					zap.Int("attempt", attempt),
					zap.Int("max_retries", maxRetries),
				)
				a.hotkeys.Unregister()
				time.Sleep(retryDelay)
			}
		}

		if !healthy {
			a.logger.Warn(
				"Hotkey listener failed to recover after max reinitialization attempts",
				zap.Int("max_retries", maxRetries),
			)

			return
		}
	}

	a.logger.Debug("Hotkey listener reinitialized")
}

// handleWakeFromSleep reinitializes input after resume. Never call it from
// the liveness watcher, since resetting the session asks for RemoteDesktop
// consent again.
func (a *App) handleWakeFromSleep() {
	a.reinitializeHotkeysAfterSleep()

	a.logger.Info("Input listeners reinitialized after sleep/wake")
}
