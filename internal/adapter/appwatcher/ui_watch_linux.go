//go:build linux

package appwatcher

import (
	"sync"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// uiWatch holds the injected source. mu is a leaf below the mode handler's
// lock, held only to copy the pointer.
var uiWatch struct {
	mu     sync.Mutex
	source ports.UIChangeSource
}

// SetUIChangeSource sets the AT-SPI client hints auto-refresh watches with. A
// nil source makes the watch fail.
func (w *Watcher) SetUIChangeSource(source ports.UIChangeSource) {
	uiWatch.mu.Lock()
	defer uiWatch.mu.Unlock()

	uiWatch.source = source
}

// platformWatchFocusedAppUI points the source at the app hints just scanned.
// The source listens on a separate goroutine, so this returns at once.
func platformWatchFocusedAppUI() error {
	uiWatch.mu.Lock()
	source := uiWatch.source
	uiWatch.mu.Unlock()

	if source == nil {
		return derrors.New(
			derrors.CodeNotSupported,
			"no AT-SPI client is available to watch the focused application's UI",
		)
	}

	err := source.WatchUI(globalLinuxWatcher.handleUIChanged)
	if err != nil {
		return err
	}

	globalLinuxWatcher.uiWatching.Store(true)

	return nil
}

func platformStopWatchingUI() {
	globalLinuxWatcher.uiWatching.Store(false)

	uiWatch.mu.Lock()
	source := uiWatch.source
	uiWatch.mu.Unlock()

	if source != nil {
		source.StopWatchingUI()
	}
}
