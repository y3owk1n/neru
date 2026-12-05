//go:build windows

package appwatcher

import (
	"sync"

	winplatform "github.com/y3owk1n/neru/internal/adapter/platform/windows"
	"github.com/y3owk1n/neru/internal/derrors"
)

// uiWatch holds the WinEvent watcher behind hints auto-refresh. It starts on
// the first watch, so nothing is hooked and no thread runs while auto-refresh
// is off. A stop only unhooks and leaves the idle thread for the next watch.
// Joining the thread would wait on the classifier, which may be inside a call
// to the watched application, while the mode handler holds its lock.
var uiWatch struct {
	mu      sync.Mutex
	watcher *winplatform.UIChangeWatcher
}

// platformWatchFocusedAppUI points the WinEvent watcher at the application in
// the foreground. The watcher hooks it on its own thread, so this returns at
// once.
func platformWatchFocusedAppUI() error {
	uiWatch.mu.Lock()
	defer uiWatch.mu.Unlock()

	if uiWatch.watcher == nil {
		watcher, err := winplatform.StartUIChangeWatcher(globalWindowsWatcher.handleUIChanged)
		if err != nil {
			return derrors.Wrap(
				err,
				derrors.CodeActionFailed,
				"failed to start the UI change watcher",
			)
		}

		uiWatch.watcher = watcher
	}

	globalWindowsWatcher.uiWatching.Store(true)
	uiWatch.watcher.Watch()

	return nil
}

func platformStopWatchingUI() {
	uiWatch.mu.Lock()
	defer uiWatch.mu.Unlock()

	globalWindowsWatcher.uiWatching.Store(false)

	if uiWatch.watcher != nil {
		uiWatch.watcher.Unwatch()
	}
}

// stopUIWatcher ends the watcher's thread at shutdown, which runs outside the
// mode handler's lock.
func stopUIWatcher() {
	uiWatch.mu.Lock()
	watcher := uiWatch.watcher
	uiWatch.watcher = nil
	uiWatch.mu.Unlock()

	globalWindowsWatcher.uiWatching.Store(false)

	if watcher != nil {
		watcher.Stop()
	}
}
