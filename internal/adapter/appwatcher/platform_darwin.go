//go:build darwin

package appwatcher

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/platform/darwin"
)

// uiObserverMessagingTimeoutSeconds bounds each accessibility call the UI
// observer makes to the application it watches, so a wedged application
// cannot hang the observer thread. It applies to that application only.
const uiObserverMessagingTimeoutSeconds = 0.25

func platformRegisterWatcher(w *Watcher) {
	darwin.SetAppWatcher(darwin.AppWatcherInterface(w))
	darwin.SetAXObserverHandler(w.HandleUIChanged)
}

func platformStartWatcher() {
	darwin.StartAppWatcher()
}

func platformStopWatcher() {
	darwin.UnwatchObserver()
	darwin.StopAppWatcher()
}

func platformSetMCDetection(enabled bool) {
	darwin.SetDetectMissionControlEnabled(enabled)
}

// platformWatchFocusedAppUI points the UI observer at the focused
// application's process. When that process cannot be resolved, or is Neru
// itself showing an alert, the current watch stays, because dropping it would
// leave nothing to report changes.
func platformWatchFocusedAppUI(logger *zap.Logger) error {
	pid := darwin.ObserverFocusedAppPID()
	if pid <= 0 {
		logger.Debug("Focused application unresolved or Neru, keeping the UI watch")

		return nil
	}

	if !darwin.WatchObserver(pid, uiObserverMessagingTimeoutSeconds) {
		logger.Debug("UI watch failed", zap.Int("pid", pid))
	}

	return nil
}

func platformStopWatchingUI() {
	darwin.UnwatchObserver()
}
