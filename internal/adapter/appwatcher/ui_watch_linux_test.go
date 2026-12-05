//go:build linux

package appwatcher

import (
	"testing"
	"time"

	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/ports"
)

type fakeUISource struct {
	err      error
	onChange func()
	stops    int
}

func (f *fakeUISource) WatchUI(onChange func()) error {
	if f.err != nil {
		return f.err
	}

	f.onChange = onChange

	return nil
}

func (f *fakeUISource) StopWatchingUI() { f.stops++ }

func useUISource(t *testing.T, watcher *Watcher, source ports.UIChangeSource) {
	t.Helper()

	globalLinuxWatcher.register(watcher)
	watcher.SetUIChangeSource(source)

	t.Cleanup(func() {
		watcher.SetUIChangeSource(nil)
		globalLinuxWatcher.uiWatching.Store(false)
		globalLinuxWatcher.register(nil)
	})
}

func TestWatcher_WatchFocusedAppUI_ForwardsTheSourcesChanges(t *testing.T) {
	watcher := NewWatcher(nil)
	source := &fakeUISource{}
	useUISource(t, watcher, source)

	changes := 0

	watcher.OnUIChanged(func() { changes++ })

	err := watcher.WatchFocusedAppUI()
	if err != nil {
		t.Fatalf("WatchFocusedAppUI() error = %v", err)
	}

	if !globalLinuxWatcher.uiWatching.Load() {
		t.Error("front-app switches are not reported while the UI is watched")
	}

	source.onChange()

	if changes != 1 {
		t.Errorf("UI changes delivered = %d, want 1", changes)
	}

	watcher.StopWatchingUI()

	if source.stops != 1 || globalLinuxWatcher.uiWatching.Load() {
		t.Errorf("after stop: source stops = %d, watching = %v, want 1 and false",
			source.stops, globalLinuxWatcher.uiWatching.Load())
	}
}

func TestWatcher_WatchFocusedAppUI_PassesOnTheSourcesRefusal(t *testing.T) {
	watcher := NewWatcher(nil)
	useUISource(t, watcher, &fakeUISource{
		err: derrors.New(derrors.CodeNotSupported, "no AT-SPI bus"),
	})

	err := watcher.WatchFocusedAppUI()
	if !derrors.IsNotSupported(err) {
		t.Fatalf("WatchFocusedAppUI() error = %v, want CodeNotSupported", err)
	}

	if globalLinuxWatcher.uiWatching.Load() {
		t.Error("a refused watch reports front-app switches")
	}
}

func TestLinuxAppWatcher_Tick_ReportsFrontSwitchesOnlyWhileWatching(t *testing.T) {
	watcher := NewWatcher(nil)

	var switches []string

	watcher.OnFrontAppSwitch(func(_, bundle string) { switches = append(switches, bundle) })

	curID := appFirefox
	poller := &linuxAppWatcher{
		identity: func(string) (string, bool) { return curID, curID != "" },
		interval: time.Millisecond,
		watcher:  watcher,
	}

	poller.tick("x11")

	curID = appKonsole

	poller.tick("x11")

	if len(switches) != 0 {
		t.Fatalf("switches while not watching = %v, want none", switches)
	}

	poller.uiWatching.Store(true)

	curID = appFirefox

	poller.tick("x11")

	curID = ""

	poller.tick("x11")

	if len(switches) != 1 || switches[0] != appFirefox {
		t.Errorf("switches while watching = %v, want [%s]", switches, appFirefox)
	}
}
