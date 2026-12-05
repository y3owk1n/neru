package modes

import (
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain"
	domainHint "github.com/y3owk1n/neru/internal/domain/hint"
)

// autoRefreshDebounce is how long the focused application's UI must stay
// quiet after a change before the scan runs.
const autoRefreshDebounce = 150 * time.Millisecond

// autoRefreshMaxWait caps how long a burst of changes can keep postponing the
// scan. Every change restarts the debounce timer, so an app whose UI never
// goes quiet would never scan on the debounce alone. Once a burst has lasted
// this long, the scan runs anyway, so an app that animates without pause
// still refreshes. It refreshes at most once every 2 seconds, because each
// scan holds h.mu for its walk.
const autoRefreshMaxWait = 2 * time.Second

// uiWatcher is the part of the app watcher port the handler uses. It points
// the UI-change observer at the focused application while hints are open and
// stops it when they close.
type uiWatcher interface {
	WatchFocusedAppUI() error
	StopWatchingUI()
}

// hintAutoRefresh turns UI changes reported while hints are open into scans:
// the debounce, the settle recheck, and the one timer they share.
//
// Its mutex is a leaf below h.mu. Code holding it never takes h.mu, and the
// change callbacks take only this mutex, because they arrive on the main queue
// and on the observer thread, where waiting for h.mu is forbidden. Methods
// with the Locked suffix require the caller to hold mu, and the others take it
// themselves.
type hintAutoRefresh struct {
	mu sync.Mutex

	// fire runs on timer expiry with the arming generation. The handler
	// installs fireHintRefresh here at construction.
	fire func(gen uint64)

	// armed is set while a hints session runs with auto_refresh on. A change
	// reported while it is clear does nothing.
	armed bool

	// timer is shared by the debounce and the settle recheck. timerGen
	// identifies the current arming. Every arm and every teardown bumps it, so
	// a fire whose timer was replaced while the fire waited for h.mu sees a
	// mismatched generation and touches nothing.
	timer    *time.Timer
	timerGen uint64

	burstOpen   bool
	scanPending bool
	burstStart  time.Time
	debounce    time.Duration
	maxWait     time.Duration

	settling        bool
	interval        time.Duration
	checksLeft      int
	lastFingerprint uint64
}

// arm starts accepting changes and sets the debounce window, and the max-wait
// cap, which is never shorter than the window. It runs on every hints
// activation while auto_refresh is on.
func (ar *hintAutoRefresh) arm(debounce time.Duration) {
	ar.mu.Lock()
	defer ar.mu.Unlock()

	ar.armed = true
	ar.debounce = debounce
	ar.maxWait = max(debounce, autoRefreshMaxWait)
}

// isArmed reports whether a hints session is accepting changes.
func (ar *hintAutoRefresh) isArmed() bool {
	ar.mu.Lock()
	defer ar.mu.Unlock()

	return ar.armed
}

// disarm stops accepting changes and clears every pending scan. It reports
// whether it was armed.
func (ar *hintAutoRefresh) disarm() bool {
	ar.mu.Lock()
	defer ar.mu.Unlock()

	wasArmed := ar.armed
	ar.armed = false
	ar.stopAllLocked()

	return wasArmed
}

// stopAll cancels any pending timer and clears the burst and settle state, and
// keeps accepting changes.
func (ar *hintAutoRefresh) stopAll() {
	ar.mu.Lock()
	defer ar.mu.Unlock()

	ar.stopAllLocked()
}

// stopAllLocked cancels the timer and clears the burst and settle state.
// Bumping the generation invalidates a fire already past its timer. Caller
// must hold mu.
func (ar *hintAutoRefresh) stopAllLocked() {
	ar.burstOpen = false
	ar.scanPending = false
	ar.lastFingerprint = 0
	ar.stopSettleLocked()
}

// onChange records a UI change. The scan runs later, when the timer fires,
// which also collapses the run of notifications one page load posts into one
// scan.
func (ar *hintAutoRefresh) onChange() {
	ar.mu.Lock()
	defer ar.mu.Unlock()

	if !ar.armed {
		return
	}

	now := time.Now()

	// A change during the settle recheck means notifications flow again, so
	// the settle ends and the debounce takes over from this change. The scan
	// that follows starts a fresh settle.
	if ar.settling {
		ar.stopSettleLocked()

		ar.burstOpen = false
	}

	if !ar.burstOpen {
		ar.burstOpen = true
		ar.burstStart = now
	}

	ar.scanPending = true
	ar.armBurstTimerLocked(now)
}

// admit decides whether a manual refresh scans now or waits. When the
// debounce is idle, or its timer is paused for typing, it returns true and
// the caller scans at once, so a manual refresh is never delayed. When a scan
// already ran inside the current window, it returns false and leaves one
// trailing scan for when the window closes.
func (ar *hintAutoRefresh) admit() bool {
	ar.mu.Lock()
	defer ar.mu.Unlock()

	now := time.Now()

	// A manual refresh outranks a running settle. Waiting behind its next
	// check would leave the overlay on the hints the user just acted on.
	if ar.settling {
		ar.stopSettleLocked()
	}

	if !ar.burstOpen || ar.timer == nil {
		ar.burstOpen = true
		ar.burstStart = now
		ar.scanPending = false
		ar.armBurstTimerLocked(now)

		return true
	}

	ar.scanPending = true
	ar.armBurstTimerLocked(now)

	return false
}

// hold pauses a pending refresh while the user types. It cancels the timer,
// so nothing scans mid-keystroke. A paused settle keeps its state. Otherwise
// the debounce is marked as owing a scan. resumeHeld releases the hold.
func (ar *hintAutoRefresh) hold() {
	ar.mu.Lock()
	defer ar.mu.Unlock()

	ar.holdLocked()
}

func (ar *hintAutoRefresh) holdLocked() {
	if ar.timer != nil {
		ar.timer.Stop()
		ar.timer = nil
	}

	if ar.settling {
		return
	}

	ar.burstOpen = true
	ar.scanPending = true
	ar.burstStart = time.Now()
}

// resumeHeld re-arms a refresh paused while the user typed. A paused settle
// resumes at its current interval, and an owed debounce scan re-arms its
// timer. When nothing is owed, or a timer already runs, nothing changes.
func (ar *hintAutoRefresh) resumeHeld() {
	ar.mu.Lock()
	defer ar.mu.Unlock()

	if !ar.armed || ar.timer != nil {
		return
	}

	if ar.settling {
		ar.armTimerLocked(ar.interval)

		return
	}

	if ar.scanPending {
		ar.armBurstTimerLocked(time.Now())
	}
}

// takeFire claims the fire of timer generation gen. current is false when the
// timer was replaced or torn down since, and then nothing changes. When
// midTyping is set, the refresh is held instead and nothing is owed now.
// Otherwise settling reports a settle check is due, and scan a debounce scan.
func (ar *hintAutoRefresh) takeFire(gen uint64, midTyping bool) (bool, bool, bool) {
	ar.mu.Lock()
	defer ar.mu.Unlock()

	if gen != ar.timerGen || !ar.armed {
		return false, false, false
	}

	if midTyping {
		ar.holdLocked()

		return false, false, true
	}

	settling := ar.settling
	scan := ar.scanPending

	if !settling {
		ar.scanPending = false
		ar.burstOpen = false
	}

	ar.timer = nil

	return settling, scan, true
}

// armBurstTimerLocked (re)arms the timer to fire after the debounce window,
// but never later than the max-wait cap measured from the first change of the
// burst. Caller must hold mu.
func (ar *hintAutoRefresh) armBurstTimerLocked(now time.Time) {
	delay := min(ar.debounce, ar.burstStart.Add(ar.maxWait).Sub(now))
	ar.armTimerLocked(max(delay, 0))
}

// armTimerLocked replaces the timer with one firing after delay, stamped with
// a fresh generation so any earlier pending fire proves stale. Caller must
// hold mu.
func (ar *hintAutoRefresh) armTimerLocked(delay time.Duration) {
	if ar.timer != nil {
		ar.timer.Stop()
	}

	ar.timerGen++
	gen := ar.timerGen
	ar.timer = time.AfterFunc(delay, func() { ar.fire(gen) })
}

// NoteUIChange records a change to what is on screen: an accessibility
// notification from the watched app, a front-application switch, a menu
// opening or closing, Mission Control opening or closing, or a scroll Neru
// performed. Open hints scan again once the changes stop, and wait while the
// user types. It takes only the auto-refresh leaf lock, never h.mu, so the app
// watcher may call it from the main queue and from the observer thread.
// Outside a hints session with auto_refresh on it does nothing.
func (h *Handler) NoteUIChange() {
	h.autoRefresh.onChange()
}

// fireHintRefresh runs when the shared timer expires, for both the debounce
// and the settle recheck. It takes h.mu first and the auto-refresh mutex
// second, never the other way around.
func (h *Handler) fireHintRefresh(gen uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()

	settling, scan, current := h.autoRefresh.takeFire(gen, h.isMidTyping())
	if !current {
		return
	}

	if settling {
		h.runSettleCheck()

		return
	}

	if !scan {
		return
	}

	h.runAutoRefreshScan()
	h.beginSettle()
}

// autoRefreshEnabled reports whether open hints follow UI changes. Caller must
// hold h.mu.
func (h *handlerState) autoRefreshEnabled() bool {
	return h.uiWatcher != nil && h.config != nil && h.config.Hints.AutoRefresh.Enabled
}

// refreshHintSession scans the open session again with the session's own
// flags, for refresh_hints and the passthrough re-scan, once admitHintRefresh
// lets it. An activation that brings flags of its own never comes through
// here, because a trailing scan replays the session's flags and would drop
// them. Caller must hold h.mu.
func (h *handlerState) refreshHintSession() {
	if !h.admitHintRefresh() {
		return
	}

	h.activateHintModeInternal(h.hintSessionActivation())
}

// admitHintRefresh decides whether a refresh of the session that is not the
// automatic scan itself (refresh_hints, a passthrough re-scan) scans now.
// While the user types a search query the refresh is held instead and released
// when the search ends, so the query survives. With nothing armed, as on a
// platform with no UI-change source, every refresh scans now. Caller must hold
// h.mu.
func (h *handlerState) admitHintRefresh() bool {
	if !h.autoRefresh.isArmed() {
		return true
	}

	if h.hintSearchInProgress() {
		h.autoRefresh.hold()

		return false
	}

	return h.autoRefresh.admit()
}

// runAutoRefreshScan performs one automatic scan with the session's flags. It
// re-enters the activation a manual refresh uses, marked so an empty or failed
// scan keeps the session. Caller must hold h.mu.
func (h *handlerState) runAutoRefreshScan() {
	if h.appState.CurrentMode() != domain.ModeHints || !h.autoRefreshEnabled() ||
		h.hints == nil || h.hints.Context == nil || h.hints.Context.TargetsSupplied() {
		return
	}

	h.logger.Debug("Hints auto-refresh scanning")

	h.autoRefreshScanning = true
	defer func() { h.autoRefreshScanning = false }()

	h.activateHintModeInternal(h.hintSessionActivation())
}

// watchUIForHints points the UI-change observer at the focused application
// when auto_refresh is on, and stops it when it is off. It runs at the end of
// every hints activation, fresh or refresh, so the observer follows focus.
// Auto-refresh arms before the watch starts, so a change the watch reports at
// once is not dropped. A refused watch disarms it again, so on a platform with
// no UI-change source nothing is debounced, held or rechecked. Caller must
// hold h.mu.
func (h *handlerState) watchUIForHints() {
	if !h.autoRefreshEnabled() {
		h.stopWatchingUI()

		return
	}

	h.autoRefresh.arm(autoRefreshDebounce)

	watchErr := h.uiWatcher.WatchFocusedAppUI()
	if watchErr != nil {
		if !derrors.IsNotSupported(watchErr) {
			h.logger.Warn("Failed to watch the focused application's UI", zap.Error(watchErr))
		}

		// A watch an earlier activation took may still run, so stop it too.
		h.stopWatchingUI()
	}
}

// stopWatchingUI stops the observer and drops every pending refresh. It runs
// when hints close, which every reload does first, and when an activation
// finds auto_refresh off. The disarm comes first, so a change already on its
// way is ignored. Only an armed session has a watch to stop, so with
// auto_refresh off the watcher is never called. Caller must hold h.mu.
func (h *handlerState) stopWatchingUI() {
	if h.autoRefresh.disarm() {
		h.uiWatcher.StopWatchingUI()
	}
}

// resumeAutoRefreshIfIdle lets a scan held for typing run once nothing is
// typed any more, as when a backspace empties the label or a key that matches
// nothing clears it. It runs on hint keys, so with auto_refresh off it
// returns before reading anything else. Caller must hold h.mu.
func (h *handlerState) resumeAutoRefreshIfIdle() {
	if !h.autoRefreshEnabled() || h.isMidTyping() {
		return
	}

	h.autoRefresh.resumeHeld()
}

// isMidTyping reports whether the user has started a selection a refresh would
// throw away: a search query or a search box they just opened, a partly typed
// label, or a label still owed after a search confirm matched several hints.
// Caller must hold h.mu.
func (h *handlerState) isMidTyping() bool {
	if h.hints == nil || h.hints.Context == nil {
		return false
	}

	if h.hintLabelSelectionPending || h.hintSearchInProgress() {
		return true
	}

	// A search box the user opened counts before anything is typed in it,
	// because a refresh closes it. One the session opened with --search does
	// not, since the refresh opens it again.
	if h.hints.Context.SearchActive() && !h.hints.Context.StartWithSearch() {
		return true
	}

	manager := h.hints.Context.Manager()

	return manager != nil && manager.CurrentInput() != ""
}

// hintSearchInProgress reports whether the user is typing a hint search
// query. Caller must hold h.mu.
func (h *handlerState) hintSearchInProgress() bool {
	return h.hints != nil && h.hints.Context != nil &&
		h.hints.Context.SearchActive() && h.hints.Context.SearchQuery() != ""
}

// publishEmptyHints replaces the hints with an empty set when an automatic
// scan finds nothing, as on a page caught mid-load. The overlay redraws blank,
// the router has nothing stale to match, the indicator keeps running, and the
// next change fills the hints again. Caller must hold h.mu.
func (h *handlerState) publishEmptyHints() {
	if h.hints == nil || h.hints.Context == nil || h.hints.Context.Manager() == nil {
		return
	}

	setErr := h.hints.Context.SetHints(domainHint.NewCollection(nil))
	if setErr != nil {
		h.logger.Warn("Failed to clear hints after an empty automatic scan", zap.Error(setErr))
	}

	h.startIndicatorPolling(domain.ModeHints)
}
