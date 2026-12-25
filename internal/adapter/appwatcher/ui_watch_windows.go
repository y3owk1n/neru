//go:build windows

package appwatcher

import (
	"sync"

	winplatform "github.com/y3owk1n/neru/v2/internal/adapter/platform/windows"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// uiWatch holds the WinEvent watcher behind hints auto-refresh. It starts on
// the first watch. A stop only unhooks and keeps the thread, since joining it
// could wait on a call into the watched app while the mode handler holds its
// lock.
var uiWatch struct {
	mu      sync.Mutex
	watcher *winplatform.UIChangeWatcher
}

// platformWatchFocusedAppUI points the WinEvent watcher at the foreground app.
// The hook happens on the watcher's thread, so this returns at once.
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

// stopUIWatcher ends the watcher's thread at shutdown, outside the mode
// handler's lock.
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
