//go:build windows

package appwatcher

import (
	"sync"
	"sync/atomic"

	"go.uber.org/zap"

	winplatform "github.com/y3owk1n/neru/v2/internal/adapter/platform/windows"
)

// The foreground hook and the display window run on their own pump threads
// and only offer to a channel of one, latest wins. A goroutine here dispatches,
// so Watcher callbacks never run inside a Win32 callback (ADR 0005). The app
// identity is the executable path.
//
// globalWindowsWatcher is the process-wide backend.
var globalWindowsWatcher = &windowsAppWatcher{
	subscribe: func(callback func(uintptr)) (func(), error) {
		hook, err := winplatform.StartForegroundWatcher(callback)
		if err != nil {
			return nil, err
		}

		return hook.Stop, nil
	},
	subscribeDisplay: func(callback func()) (func(), error) {
		watcher, err := winplatform.StartDisplayWatcher(callback)
		if err != nil {
			return nil, err
		}

		return watcher.Stop, nil
	},
	foreground: func() uintptr {
		hwnd, _ := winplatform.ForegroundWindowHandle()

		return hwnd
	},
	identity: winplatform.WindowApplicationIdentity,
}

// windowsAppWatcher turns foreground window changes into activate and
// deactivate calls on the registered Watcher.
type windowsAppWatcher struct {
	// subscribe installs the foreground hook and returns its stop func. Tests
	// inject it.
	subscribe func(callback func(uintptr)) (func(), error)
	// subscribeDisplay installs the display change window and returns its stop
	// func. Tests inject it.
	subscribeDisplay func(callback func()) (func(), error)
	// foreground samples the foreground HWND once at start, so the keymap has
	// an app before the first switch.
	foreground func() uintptr
	// identity resolves an HWND to (appName, bundleID). ok=false means no app
	// has focus.
	identity func(hwnd uintptr) (string, string, bool)

	mu      sync.Mutex
	watcher *Watcher
	stopCh  chan struct{}
	unhook  func()
	// unhookDisplay stops the display watcher. Nil if it failed to install.
	unhookDisplay func()
	wg            sync.WaitGroup

	// lastID and lastName are the last dispatched identity, "" for none, and
	// lastHWND its window. Only the dispatch goroutine touches them.
	lastID   string
	lastName string
	lastHWND uintptr

	// uiWatching is set while hints auto-refresh watches the UI. Only then does
	// tick report a front app switch, as on macOS.
	uiWatching atomic.Bool
}

func (l *windowsAppWatcher) register(w *Watcher) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.watcher = w
}

// start installs the hook and starts the dispatch goroutine. Idempotent. If
// the hook fails it warns and stays idle, and per-app config is resolved when
// a mode opens.
func (l *windowsAppWatcher) start() {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.watcher == nil || l.stopCh != nil {
		return
	}

	events := make(chan uintptr, 1)
	displayEvents := make(chan struct{}, 1)
	l.lastID, l.lastName, l.lastHWND = "", "", 0

	unhook, err := l.subscribe(func(hwnd uintptr) { offer(events, hwnd) })
	if err != nil {
		l.watcher.logger.Warn(
			"Foreground hook install failed; per-app config settles when a mode opens",
			zap.Error(err),
		)

		return
	}

	// Publish the current front app now. The hook is already live, so a hook
	// event already in the slot is newer and wins. The loop starts after this,
	// so the newest identity is dispatched last.
	select {
	case events <- l.foreground():
	default:
	}

	// Without the display watcher only hotplug is lost. The overlay still
	// resizes on each activation.
	unhookDisplay, err := l.subscribeDisplay(func() { offerToken(displayEvents) })
	if err != nil {
		l.watcher.logger.Warn(
			"Display-change window install failed; overlays follow display changes on the next activation only",
			zap.Error(err),
		)
	}

	l.unhook = unhook
	l.unhookDisplay = unhookDisplay
	l.stopCh = make(chan struct{})

	l.wg.Add(1)

	go l.loop(l.stopCh, events, displayEvents)
}

// stop unhooks first so nothing offers after the loop exits, then joins it.
func (l *windowsAppWatcher) stop() {
	l.mu.Lock()

	if l.stopCh == nil {
		l.mu.Unlock()

		return
	}

	stopCh, unhook, unhookDisplay := l.stopCh, l.unhook, l.unhookDisplay
	l.stopCh, l.unhook, l.unhookDisplay = nil, nil, nil

	l.mu.Unlock()

	unhook()

	if unhookDisplay != nil {
		unhookDisplay()
	}

	close(stopCh)
	l.wg.Wait()
}

// offer hands an HWND to the dispatch goroutine without blocking. A burst
// collapses to the newest. Runs on the hook's pump thread, so it takes the
// channel as an argument.
func offer(events chan uintptr, hwnd uintptr) {
	for {
		select {
		case events <- hwnd:
			return
		default:
		}

		select {
		case <-events:
		default:
		}
	}
}

// offerToken is offer for the display channel. A burst collapses to one
// pending refresh. Runs on the display watcher's pump thread.
func offerToken(events chan struct{}) {
	select {
	case events <- struct{}{}:
	default:
	}
}

func (l *windowsAppWatcher) loop(
	stopCh <-chan struct{},
	events <-chan uintptr,
	displayEvents <-chan struct{},
) {
	defer l.wg.Done()

	for {
		select {
		case <-stopCh:
			return
		case hwnd := <-events:
			l.tick(hwnd)
		case <-displayEvents:
			l.watcher.HandleScreenParametersChanged()
		}
	}
}

// tick resolves one foreground HWND and dispatches the change. Losing focus to
// no app emits only a deactivate. While the UI is watched, any new foreground
// window counts as a front app switch, even one from the same app.
func (l *windowsAppWatcher) tick(hwnd uintptr) {
	name, appID, ok := l.identity(hwnd)
	if !ok {
		name, appID = "", ""
	}

	if hwnd != l.lastHWND {
		l.lastHWND = hwnd

		if appID != "" && l.uiWatching.Load() {
			l.watcher.HandleFrontAppSwitch(name, appID)
		}
	}

	if appID == l.lastID {
		return
	}

	prevID, prevName := l.lastID, l.lastName
	l.lastID, l.lastName = appID, name

	if prevID != "" {
		l.watcher.HandleDeactivate(prevName, prevID)
	}

	if appID != "" {
		l.watcher.HandleActivate(name, appID)
	}
}

// handleUIChanged forwards a structural change the UI change watcher found.
func (l *windowsAppWatcher) handleUIChanged() {
	l.mu.Lock()
	watcher := l.watcher
	l.mu.Unlock()

	if watcher != nil {
		watcher.HandleUIChanged("winevent")
	}
}

func platformRegisterWatcher(w *Watcher) { globalWindowsWatcher.register(w) }
func platformStartWatcher()              { globalWindowsWatcher.start() }

func platformStopWatcher() {
	stopUIWatcher()
	globalWindowsWatcher.stop()
}

// platformSetMCDetection does nothing. Mission Control is macOS only.
func platformSetMCDetection(_ bool) {}
