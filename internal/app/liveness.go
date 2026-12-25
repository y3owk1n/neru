package app

import (
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/ports"
)

// livenessInterval is how often the liveness watcher checks, and so how long
// a disabled tap or lost permission goes unnoticed.
const livenessInterval = 5 * time.Second

// listenerRetryMax caps the backoff between restarts of a stopped hotkey
// listener (say, its last keyboard was unplugged). Each failure multiplies the
// wait by listenerBackoffFactor.
const (
	listenerRetryMax      = 5 * time.Minute
	listenerBackoffFactor = 2
)

// livenessState is the previous liveness check's result.
type livenessState struct {
	// permissionLost means the permission check failed.
	permissionLost bool
	// tapStuck means a tap stayed off after being re-enabled.
	tapStuck bool
	// permissionReturns is the tap's count of permission returns.
	permissionReturns int
	// listenerSkips is how many checks to skip before the next listener
	// restart. listenerBackoff is what the next attempt sets it to. Zero means
	// the listener runs.
	listenerSkips   int
	listenerBackoff int
}

// startLivenessWatcher checks every livenessInterval that the taps are on,
// the permission is granted and the hotkey listener runs. It must never wait
// on the main thread, since Cleanup waits for it there after the main queue
// stops.
func (a *App) startLivenessWatcher() {
	done := make(chan struct{})
	a.livenessDone = done

	// Startup can run without the permission, so seed from the launch state.
	a.livenessMu.Lock()
	a.liveness.permissionLost = a.systemPort.CheckPermissions(a.ctx) != nil
	a.livenessMu.Unlock()

	go func() {
		defer close(done)

		ticker := time.NewTicker(livenessInterval)
		defer ticker.Stop()

		for {
			select {
			case <-a.ctx.Done():
				return
			case <-ticker.C:
				a.checkLiveness()
			}
		}
	}()
}

// waitForLivenessWatcher waits for the watcher to stop. Cancel the app
// context first.
func (a *App) waitForLivenessWatcher() {
	if a.livenessDone != nil {
		<-a.livenessDone
	}
}

// checkLiveness runs one check and acts on changes since the last one.
func (a *App) checkLiveness() {
	a.livenessMu.Lock()
	defer a.livenessMu.Unlock()

	returned := false

	if checker, ok := a.eventTap.(ports.EventTapLivenessChecker); ok {
		live := checker.CheckLiveness()
		if live.Stuck && !a.liveness.tapStuck {
			a.logger.Warn("An event tap stayed off after being turned back on",
				zap.Int("reenabled", live.Reenabled))
		}

		a.liveness.tapStuck = live.Stuck
		returned = live.PermissionReturns != a.liveness.permissionReturns
		a.liveness.permissionReturns = live.PermissionReturns
	}

	a.checkHotkeyListener()

	lost := a.systemPort.CheckPermissions(a.ctx) != nil
	if lost == a.liveness.permissionLost {
		// A loss and return between checks shows only in the tap's count.
		if returned && !lost {
			a.refreshHotkeysAfterPermissionReturned()
		}

		return
	}

	a.liveness.permissionLost = lost

	if lost {
		a.logger.Warn("Accessibility permission lost")

		// Without the permission macOS stops sending keys to the mode tap, so
		// exit the open mode. Exiting may wait on the main queue, so use a
		// goroutine.
		if a.ctx.Err() == nil {
			go a.ExitMode()
		}

		notifyErr := a.systemPort.ShowNotification(
			a.ctx,
			"Neru lost the Accessibility permission",
			"Hotkeys and hints stop working until it is granted again in System Settings.",
		)
		if notifyErr != nil {
			a.logger.Debug("Permission notification not shown", zap.Error(notifyErr))
		}

		return
	}

	a.logger.Info("Accessibility permission granted")
	a.refreshHotkeysAfterPermissionReturned()
}

// checkHotkeyListener re-registers hotkeys when the backend reports its
// listener stopped (the Wayland evdev listener, after losing devices or a
// reload). Waits while a mode is open and backs off between retries. Leaves
// the libei session alone, since resetting it asks for RemoteDesktop consent.
func (a *App) checkHotkeyListener() {
	reporter, ok := a.hotkeyManager.(ports.HotkeyHealthReporter)
	if !ok || !a.appState.HotkeysRegistered() || reporter.HealthCheck() {
		a.liveness.listenerSkips = 0
		a.liveness.listenerBackoff = 0

		return
	}

	if a.appState.CurrentMode() != ModeIdle {
		return
	}

	if a.liveness.listenerSkips > 0 {
		a.liveness.listenerSkips--

		return
	}

	if a.liveness.listenerBackoff == 0 {
		a.logger.Warn("Hotkey listener stopped, registering hotkeys again")
	}

	a.liveness.listenerSkips = a.liveness.listenerBackoff
	a.liveness.listenerBackoff = min(
		max(1, listenerBackoffFactor*a.liveness.listenerBackoff),
		int(listenerRetryMax/livenessInterval),
	)

	if a.ctx.Err() == nil {
		go a.hotkeys.ForceRefresh()
	}
}

// refreshHotkeysAfterPermissionReturned re-registers hotkeys. macOS won't
// create the hotkey tap without the permission, so ones registered meanwhile
// are missing. Registering waits on the main queue, so use a goroutine.
func (a *App) refreshHotkeysAfterPermissionReturned() {
	if a.ctx.Err() == nil {
		go a.hotkeys.ForceRefresh()
	}
}
