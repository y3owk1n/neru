//go:build darwin

package appwatcher

import (
	"sync/atomic"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/darwin"
)

// uiObserverMessagingTimeoutSeconds bounds each AX call to the watched app, so
// a wedged app can't hang the observer thread.
const uiObserverMessagingTimeoutSeconds = 0.25

// uiWatchOn is whether the UI watch runs. The front switch and menu sources are
// system wide, so they start with the first watch and stop with the unwatch.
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

// platformWatchFocusedAppUI points the UI observer at the focused app. It runs
// in the background, so the mode handler can call it under its lock.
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
