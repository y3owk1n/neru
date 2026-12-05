//go:build darwin

package appwatcher

import (
	"sync/atomic"

	"github.com/y3owk1n/neru/internal/adapter/platform/darwin"
)

// uiObserverMessagingTimeoutSeconds bounds each accessibility call the UI
// observer makes to the application it watches, so a wedged application
// cannot hang the observer thread. It applies to that application only.
const uiObserverMessagingTimeoutSeconds = 0.25

// uiWatchOn is whether the UI watch runs. The front-switch and menu tracking
// sources fire system-wide, so they start with the first watch and stop with
// the unwatch.
var uiWatchOn atomic.Bool

func platformRegisterWatcher(w *Watcher) {
	darwin.SetAppWatcher(darwin.AppWatcherInterface(w))
	darwin.SetAXObserverHandler(w.HandleUIChanged)
}

func platformStartWatcher() {
	darwin.StartAppWatcher()
}

func platformStopWatcher() {
	platformStopWatchingUI()
	darwin.StopAppWatcher()
}

func platformSetMCDetection(enabled bool) {
	darwin.SetDetectMissionControlEnabled(enabled)
}

// platformWatchFocusedAppUI points the UI observer at the focused
// application's process. The bridge does it in the background, so the mode
// handler calls this under its lock without waiting on that application.
func platformWatchFocusedAppUI() error {
	if uiWatchOn.CompareAndSwap(false, true) {
		darwin.StartUIChangeSourcesInBackground()
	}

	darwin.WatchFocusedAppInBackground(uiObserverMessagingTimeoutSeconds)

	return nil
}

func platformStopWatchingUI() {
	if !uiWatchOn.CompareAndSwap(true, false) {
		return
	}

	darwin.StopUIChangeSourcesInBackground()
	darwin.UnwatchInBackground()
}
