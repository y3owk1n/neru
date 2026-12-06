package app

import (
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/ports"
)

// livenessInterval is how often the liveness watcher checks. It bounds how
// long a tap macOS turned off, or a lost permission, goes unnoticed.
const livenessInterval = 5 * time.Second

// livenessState is what the previous liveness check found.
type livenessState struct {
	// permissionLost is a failed permission check.
	permissionLost bool
	// tapStuck is a tap that stayed off after being turned back on.
	tapStuck bool
	// permissionReturns is the tap's count of permission returns.
	permissionReturns int
}

// startLivenessWatcher checks every livenessInterval, until the app context
// ends, that the taps are on and the permission is still granted. It runs off
// the key path and never waits on the main thread, because Cleanup waits for
// it there after the main queue has stopped.
func (a *App) startLivenessWatcher() {
	done := make(chan struct{})
	a.livenessDone = done

	// Startup can go on without the permission, so the first check compares
	// against what launch had rather than against granted.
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

// waitForLivenessWatcher returns once the watcher has stopped. The app context
// has to be canceled first.
func (a *App) waitForLivenessWatcher() {
	if a.livenessDone != nil {
		<-a.livenessDone
	}
}

// checkLiveness runs one check and acts on what changed since the previous one.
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

	lost := a.systemPort.CheckPermissions(a.ctx) != nil
	if lost == a.liveness.permissionLost {
		// A loss and return between two checks shows only in the tap's count.
		if returned && !lost {
			a.refreshHotkeysAfterPermissionReturned()
		}

		return
	}

	a.liveness.permissionLost = lost

	if lost {
		a.logger.Warn("Accessibility permission lost")

		// macOS stops sending keys to the mode tap without the permission, so an
		// open mode could never be closed from the keyboard. Exiting may wait on
		// the main queue, so it runs on its own goroutine.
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

// refreshHotkeysAfterPermissionReturned registers the hotkeys again. macOS
// refuses to create the hotkey tap without the permission, so the hotkeys
// registered while it was gone are missing. Registering waits on the main
// queue, so it runs on its own goroutine, as a focus change's refresh does.
func (a *App) refreshHotkeysAfterPermissionReturned() {
	if a.ctx.Err() == nil {
		go a.hotkeys.ForceRefresh()
	}
}
