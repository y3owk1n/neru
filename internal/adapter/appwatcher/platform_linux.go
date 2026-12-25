//go:build linux

package appwatcher

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"
	"golang.org/x/sys/unix"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/linux"
)

// The app identity is the app_id (Wayland) or WM_CLASS (X11).
//
// focusPollInterval is the polling period when linux.SubscribeFocusedApp gives
// no fd. Shorter means faster per-app hotkeys after alt-tab.
const focusPollInterval = 400 * time.Millisecond

// focusEventPollTimeout bounds one poll() wait so the loop sees cancellation.
const focusEventPollTimeout = 500 * time.Millisecond

// focusEventSafetyInterval is how often the event loop re-samples with no
// event, in case one was missed or coalesced.
const focusEventSafetyInterval = 3 * time.Second

// globalLinuxWatcher is the process-wide app watcher.
var globalLinuxWatcher = &linuxAppWatcher{
	identity:        linux.FocusedAppID,
	subscribe:       linux.SubscribeFocusedApp,
	subscribeScreen: linux.SubscribeScreenChange,
	refreshScreens:  linux.RefreshScreens,
	interval:        focusPollInterval,
}

// linuxAppWatcher samples the focused app and dispatches activation changes to
// the registered Watcher.
type linuxAppWatcher struct {
	// identity resolves the focused app_id. Tests inject it.
	identity func(backend string) (string, bool)
	// subscribe returns an fd readable on focus changes. ok=false or nil means
	// poll.
	subscribe func(backend string) (int, bool)
	// subscribeScreen returns an fd readable on display changes, ok=false when
	// there is none. Nil disables screen watching.
	subscribeScreen func(backend string) (int, bool)
	// refreshScreens reloads the platform's display cache before the screen
	// callback runs.
	refreshScreens func(backend string)
	interval       time.Duration

	mu      sync.Mutex
	watcher *Watcher
	cancel  context.CancelFunc
	wg      sync.WaitGroup

	// last is the last dispatched app_id, "" for none. Only the sample goroutine
	// touches it.
	last string

	// uiWatching is set while hints auto-refresh watches the UI. Only then does
	// tick report a front app switch, as on macOS.
	uiWatching atomic.Bool
}

// register records the Watcher that poll events are dispatched to.
func (l *linuxAppWatcher) register(w *Watcher) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.watcher = w
}

// start launches the poll loop. It is idempotent.
func (l *linuxAppWatcher) start() {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.watcher == nil || l.cancel != nil {
		return
	}

	backend := platform.DetectLinuxBackend().String()

	ctx, cancel := context.WithCancel(context.Background())
	l.cancel = cancel
	l.last = ""

	l.wg.Add(1)

	go l.loop(ctx, backend)

	// Display changes get their own goroutine so hotplug doesn't wait on the
	// focus loop.
	if l.subscribeScreen != nil {
		l.wg.Add(1)

		go l.loopScreen(ctx, backend)
	}
}

// stop halts the poll loop and waits for it to exit.
func (l *linuxAppWatcher) stop() {
	l.mu.Lock()

	if l.cancel == nil {
		l.mu.Unlock()

		return
	}

	cancel := l.cancel
	l.cancel = nil

	l.mu.Unlock()

	cancel()
	l.wg.Wait()
}

// loop samples the focused app once, then on each focus event or tick until
// ctx is canceled.
func (l *linuxAppWatcher) loop(ctx context.Context, backend string) {
	defer l.wg.Done()

	// Sample at once so per-app state converges before the first event.
	l.tick(backend)

	if l.subscribe != nil {
		if fd, ok := l.subscribe(backend); ok && fd >= 0 {
			l.watcher.logger.Debug("Using event-driven focus updates",
				zap.String("backend", backend))
			l.loopEvent(ctx, backend, fd)

			return
		}
	}

	l.watcher.logger.Debug("Polling focus updates",
		zap.String("backend", backend),
		zap.Duration("interval", l.interval))
	l.loopPoll(ctx, backend)
}

// loopPoll samples the focused app every interval until ctx is canceled.
func (l *linuxAppWatcher) loopPoll(ctx context.Context, backend string) {
	ticker := time.NewTicker(l.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.tick(backend)
		}
	}
}

// loopEvent re-samples on each focus event and every safety interval, and falls
// back to polling on hangup or error. It polls a dup of focusFD, so a close in
// the platform layer shows as POLLHUP. The dup is set close on exec again.
func (l *linuxAppWatcher) loopEvent(ctx context.Context, backend string, focusFD int) {
	dupFD, err := unix.Dup(focusFD)
	if err != nil {
		l.watcher.logger.Warn("Dup focus fd failed, falling back to polling",
			zap.String("backend", backend),
			zap.Error(err))
		l.loopPoll(ctx, backend)

		return
	}

	unix.CloseOnExec(dupFD)

	defer func() { _ = unix.Close(dupFD) }()

	pollFDs := []unix.PollFd{{Fd: int32(dupFD), Events: unix.POLLIN}}
	nextSafety := time.Now().Add(focusEventSafetyInterval)

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		_, err = unix.Poll(pollFDs, int(focusEventPollTimeout/time.Millisecond))
		if err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			// Fall back to polling so the loop doesn't spin.
			l.watcher.logger.Warn("Focus fd poll failed, falling back to polling",
				zap.String("backend", backend),
				zap.Error(err))
			l.loopPoll(ctx, backend)

			return
		}

		revents := pollFDs[0].Revents

		if revents&(unix.POLLHUP|unix.POLLERR|unix.POLLNVAL) != 0 {
			l.watcher.logger.Warn("Focus fd hung up, falling back to polling",
				zap.String("backend", backend))
			l.loopPoll(ctx, backend)

			return
		}

		if revents&unix.POLLIN != 0 {
			drainFD(dupFD)
			l.tick(backend)

			nextSafety = time.Now().Add(focusEventSafetyInterval)

			continue
		}

		// Timed out. Re-sample only once the safety interval passes, so idle X11
		// doesn't open a display every tick.
		if !time.Now().Before(nextSafety) {
			l.tick(backend)

			nextSafety = time.Now().Add(focusEventSafetyInterval)
		}
	}
}

// loopScreen refreshes the screen cache and calls HandleScreenParametersChanged
// on each display event. It returns at once with no fd (Mutter, X without
// RandR), and on hangup or error.
func (l *linuxAppWatcher) loopScreen(ctx context.Context, backend string) {
	defer l.wg.Done()

	screenFD, ok := l.subscribeScreen(backend)
	if !ok || screenFD < 0 {
		l.watcher.logger.Debug("No screen-change fd; display hotplug events disabled",
			zap.String("backend", backend))

		return
	}

	dupFD, err := unix.Dup(screenFD)
	if err != nil {
		l.watcher.logger.Warn("Dup screen fd failed; display hotplug events disabled",
			zap.String("backend", backend),
			zap.Error(err))

		return
	}

	unix.CloseOnExec(dupFD)

	defer func() { _ = unix.Close(dupFD) }()

	l.watcher.logger.Debug("Using event-driven screen-change updates",
		zap.String("backend", backend))

	pollFDs := []unix.PollFd{{Fd: int32(dupFD), Events: unix.POLLIN}}

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		_, err = unix.Poll(pollFDs, int(focusEventPollTimeout/time.Millisecond))
		if err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}

			l.watcher.logger.Warn(
				"Screen fd poll failed; display hotplug events disabled",
				zap.String("backend", backend),
				zap.Error(err),
			)

			return
		}

		revents := pollFDs[0].Revents

		if revents&(unix.POLLHUP|unix.POLLERR|unix.POLLNVAL) != 0 {
			l.watcher.logger.Warn("Screen fd hung up; display hotplug events disabled",
				zap.String("backend", backend))

			return
		}

		if revents&unix.POLLIN != 0 {
			drainFD(dupFD)

			// Refresh the cache before the callback re-queries the layout.
			if l.refreshScreens != nil {
				l.refreshScreens(backend)
			}

			l.watcher.HandleScreenParametersChanged()
		}
	}
}

// drainFD empties a non-blocking fd so a burst of events becomes one
// re-sample.
func drainFD(fd int) {
	var buf [64]byte

	for {
		n, err := unix.Read(fd, buf[:])
		if n <= 0 || err != nil {
			return
		}

		if n < len(buf) {
			return
		}
	}
}

// tick samples the focused app once and dispatches any change. Losing focus to
// no app emits only a deactivate.
func (l *linuxAppWatcher) tick(backend string) {
	appID, ok := l.identity(backend)
	if !ok {
		appID = ""
	}

	if appID == l.last {
		return
	}

	prev := l.last
	l.last = appID

	if appID != "" && l.uiWatching.Load() {
		l.watcher.HandleFrontAppSwitch(appID, appID)
	}

	// The app_id is both the app name and the bundle ID.
	if prev != "" {
		l.watcher.HandleDeactivate(prev, prev)
	}

	if appID != "" {
		l.watcher.HandleActivate(appID, appID)
	}
}

// handleUIChanged forwards a change the UI change source found.
func (l *linuxAppWatcher) handleUIChanged() {
	l.mu.Lock()
	watcher := l.watcher
	l.mu.Unlock()

	if watcher != nil {
		watcher.HandleUIChanged("atspi")
	}
}

func platformRegisterWatcher(w *Watcher) { globalLinuxWatcher.register(w) }
func platformStartWatcher()              { globalLinuxWatcher.start() }
func platformStopWatcher()               { globalLinuxWatcher.stop() }

// platformSetMCDetection does nothing. Mission Control is macOS only.
func platformSetMCDetection(_ bool) {}
