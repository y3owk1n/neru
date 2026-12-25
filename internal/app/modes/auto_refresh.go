package modes

import (
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	domainHint "github.com/y3owk1n/neru/v2/internal/domain/hint"
)

// autoRefreshDebounce is how long the focused app's UI must stay quiet
// before the scan runs.
const autoRefreshDebounce = 150 * time.Millisecond

// autoRefreshMaxWait caps how long a burst of changes can postpone the scan,
// so an app that animates nonstop still refreshes. Kept long because each scan
// holds h.mu for its walk.
const autoRefreshMaxWait = 2 * time.Second

// uiWatcher is the part of the app watcher port the handler uses, to watch
// the focused app's UI while hints are open.
type uiWatcher interface {
	WatchFocusedAppUI() error
	StopWatchingUI()
}

// hintAutoRefresh turns UI changes seen while hints are open into scans. It
// has the debounce, the settle recheck, and their shared timer.
//
// mu is a leaf below h.mu. Code holding it never takes h.mu. Change callbacks
// take only mu, since they run on the main queue and the observer thread.
// Locked suffix methods need the caller to hold mu.
type hintAutoRefresh struct {
	mu sync.Mutex

	// fire runs on timer expiry with the arming generation. Set to
	// fireHintRefresh.
	fire func(gen uint64)

	// armed is set while a hints session runs with auto_refresh on.
	armed bool

	// timer is used by both the debounce and the settle recheck. timerGen is
	// bumped on each arm and teardown, so a stale fire that waited for h.mu
	// does nothing.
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

// arm starts accepting changes and sets the debounce window and the max wait
// cap, never shorter than the window. Runs on each hints activation.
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

// stopAll cancels the timer and clears burst and settle state, but stays
// armed.
func (ar *hintAutoRefresh) stopAll() {
	ar.mu.Lock()
	defer ar.mu.Unlock()

	ar.stopAllLocked()
}

// stopAllLocked cancels the timer and clears burst and settle state. Caller
// must hold mu.
func (ar *hintAutoRefresh) stopAllLocked() {
	ar.burstOpen = false
	ar.scanPending = false
	ar.lastFingerprint = 0
	ar.stopSettleLocked()
}

// onChange records a UI change. The scan runs when the timer fires, so one
// page load's burst of notifications gives one scan.
func (ar *hintAutoRefresh) onChange() {
	ar.mu.Lock()
	defer ar.mu.Unlock()

	if !ar.armed {
		return
	}

	now := time.Now()

	// Notifications are back. End the settle recheck and start a new debounce
	// window now.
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

// admit reports whether a manual refresh scans now. If the debounce is idle
// or paused for typing, it does. If a scan already ran in this window, it
// queues one trailing scan for when the window closes.
func (ar *hintAutoRefresh) admit() bool {
	ar.mu.Lock()
	defer ar.mu.Unlock()

	now := time.Now()

	// A manual refresh stops a running settle recheck.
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

// hold pauses a pending refresh while the user types. A paused settle recheck
// keeps its state. Otherwise a scan is marked pending. resumeHeld undoes it.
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

// resumeHeld re-arms a refresh paused for typing. A settle recheck resumes at
// its interval and a pending scan re-arms its timer.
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

// takeFire claims the fire of timer generation gen. It returns settling (a
// settle check is due), scan (a debounce scan is due) and current (false if
// the timer was replaced). With midTyping set it holds the refresh.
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

// armBurstTimerLocked arms the timer for the debounce window, capped at
// maxWait from the burst's first change. Caller must hold mu.
func (ar *hintAutoRefresh) armBurstTimerLocked(now time.Time) {
	delay := min(ar.debounce, ar.burstStart.Add(ar.maxWait).Sub(now))
	ar.armTimerLocked(max(delay, 0))
}

// armTimerLocked replaces the timer with one firing after delay under a new
// generation. Caller must hold mu.
func (ar *hintAutoRefresh) armTimerLocked(delay time.Duration) {
	if ar.timer != nil {
		ar.timer.Stop()
	}

	ar.timerGen++
	gen := ar.timerGen
	ar.timer = time.AfterFunc(delay, func() { ar.fire(gen) })
}

// NoteUIChange records a screen change (an AX notification, an app
// switch, a menu or Mission Control, a Neru scroll). Open hints rescan once
// changes stop. Takes only the auto refresh leaf lock, never h.mu, so it is
// safe on the main queue and the observer thread.
func (h *Handler) NoteUIChange() {
	h.autoRefresh.onChange()
}

// fireHintRefresh runs when the shared timer expires. It takes h.mu, then the
// auto refresh mutex, never the reverse.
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

// refreshHintSession rescans the open session with its flags, for
// refresh_hints and the passthrough rescan, when admitHintRefresh allows.
// Activations with new flags must not come here, since a trailing scan would
// drop them. Caller must hold h.mu.
func (h *handlerState) refreshHintSession() {
	if !h.admitHintRefresh() {
		return
	}

	h.activateHintModeInternal(h.hintSessionActivation())
}

// admitHintRefresh reports whether a non automatic refresh scans now. During
// a search query it is held so the query isn't lost. Unarmed, it always scans.
// Caller must hold h.mu.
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

// runAutoRefreshScan runs one automatic scan with the session's flags. An
// empty or failed scan keeps the session. Caller must hold h.mu.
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

// watchUIForHints watches the focused app's UI when auto_refresh is on, and
// stops watching when off. Runs at the end of every hints activation so the
// watch follows focus. It arms before watching so no early change is lost,
// and disarms if the watch is refused. Caller must hold h.mu.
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

		// An earlier watch may still run.
		h.stopWatchingUI()
	}
}

// stopWatchingUI stops the observer and drops pending refreshes. It disarms
// first so an in flight change is ignored, and calls the watcher only when
// armed. Caller must hold h.mu.
func (h *handlerState) stopWatchingUI() {
	if h.autoRefresh.disarm() {
		h.uiWatcher.StopWatchingUI()
	}
}

// resumeAutoRefreshIfIdle lets a scan held for typing run once the input is
// empty again. Runs on every hint key, so it returns early when auto_refresh
// is off. Caller must hold h.mu.
func (h *handlerState) resumeAutoRefreshIfIdle() {
	if !h.autoRefreshEnabled() || h.isMidTyping() {
		return
	}

	h.autoRefresh.resumeHeld()
}

// isMidTyping reports whether a refresh would throw away input: a search query
// or user opened search box, a partial label, or a pending label after a
// search matched several hints. Caller must hold h.mu.
func (h *handlerState) isMidTyping() bool {
	if h.hints == nil || h.hints.Context == nil {
		return false
	}

	if h.hintLabelSelectionPending || h.hintSearchInProgress() {
		return true
	}

	// A user opened search box counts even empty, since a refresh closes it.
	// One opened by --search reopens on refresh.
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

// publishEmptyHints clears the hints when an automatic scan finds nothing,
// such as a page mid load. The indicator keeps running and the next change
// fills them again. Caller must hold h.mu.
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
