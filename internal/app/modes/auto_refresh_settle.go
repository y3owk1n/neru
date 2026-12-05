// Settle recheck. Web content often keeps rendering without posting
// accessibility notifications, so a scan can catch a page mid-render or miss
// part of a change. After each automatic scan, a settle session checks the
// page again a few times on a growing timer and compares fingerprints of the
// hint sets. The session ends at the first check that finds nothing changed,
// after autoRefreshSettleChecks checks, or when a new notification hands
// scheduling back to the debounce. Every check walks the accessibility tree
// under h.mu, where a keystroke waits on it, so the session is short and its
// length is fixed. The state lives on hintAutoRefresh in auto_refresh.go.

package modes

import (
	"time"

	"github.com/y3owk1n/neru/internal/domain"
)

// Pacing for the settle recheck. The first check runs the base interval after
// the scan, and each wait after it grows by the growth factor, so the three
// checks land about 0.25, 0.65 and 1.3 seconds after the scan.
const (
	autoRefreshSettleBaseInterval = 250 * time.Millisecond
	autoRefreshSettleGrowthFactor = 1.6
	autoRefreshSettleChecks       = 3
)

// beginSettle starts a settle session after an automatic scan, since that scan
// can have caught the page mid-render. Caller must hold h.mu.
func (h *handlerState) beginSettle() {
	if h.appState.CurrentMode() != domain.ModeHints || !h.autoRefreshEnabled() {
		return
	}

	fingerprint := h.fingerprintHints()

	h.autoRefresh.mu.Lock()
	defer h.autoRefresh.mu.Unlock()

	if !h.autoRefresh.armed {
		return
	}

	h.autoRefresh.beginSettleLocked(fingerprint)
	h.autoRefresh.armTimerLocked(autoRefreshSettleBaseInterval)
}

// runSettleCheck runs one check of the settle session. It scans again and
// compares the new hint set with the one the previous check recorded. The scan
// redraws only the hints that changed, so a check that finds nothing leaves
// the screen untouched. Caller must hold h.mu.
func (h *handlerState) runSettleCheck() {
	stillHints := h.appState.CurrentMode() == domain.ModeHints && h.autoRefreshEnabled()
	if stillHints {
		h.runAutoRefreshScan()
		// A scan can end the mode on some failure paths.
		stillHints = h.appState.CurrentMode() == domain.ModeHints
	}

	var fingerprint uint64
	if stillHints {
		fingerprint = h.fingerprintHints()
	}

	h.autoRefresh.mu.Lock()
	defer h.autoRefresh.mu.Unlock()

	// A change that arrived during the scan ended this settle and armed the
	// debounce timer. Stopping the settle here would cancel that timer.
	if !h.autoRefresh.settling {
		return
	}

	if !stillHints || !h.autoRefresh.armed {
		h.autoRefresh.stopSettleLocked()

		return
	}

	changed := fingerprint != h.autoRefresh.lastFingerprint
	h.autoRefresh.lastFingerprint = fingerprint

	if h.autoRefresh.advanceSettleLocked(changed) {
		h.autoRefresh.stopSettleLocked()

		return
	}

	h.autoRefresh.armTimerLocked(h.autoRefresh.interval)
}

// beginSettleLocked resets the settle state to the start of a session, with
// fingerprint as the baseline. Caller must hold mu.
func (ar *hintAutoRefresh) beginSettleLocked(fingerprint uint64) {
	ar.settling = true
	ar.lastFingerprint = fingerprint
	ar.interval = autoRefreshSettleBaseInterval
	ar.checksLeft = autoRefreshSettleChecks
}

// advanceSettleLocked counts a settle check and reports whether the session is
// finished, which it is once a check finds nothing changed or none are left.
// Otherwise the wait before the next check grows. Caller must hold mu.
func (ar *hintAutoRefresh) advanceSettleLocked(changed bool) bool {
	ar.checksLeft--
	if !changed || ar.checksLeft == 0 {
		return true
	}

	ar.interval = time.Duration(float64(ar.interval) * autoRefreshSettleGrowthFactor)

	return false
}

// stopSettleLocked ends the settle session and cancels the timer. Bumping the
// generation invalidates a fire that already left its timer. Caller must hold
// mu.
func (ar *hintAutoRefresh) stopSettleLocked() {
	ar.timerGen++
	ar.settling = false
	ar.interval = 0
	ar.checksLeft = 0

	if ar.timer != nil {
		ar.timer.Stop()
		ar.timer = nil
	}
}

// fingerprintHints hashes the scanned hint set (element bounds and role), so
// two scans can be compared without walking the accessibility tree again.
// Caller must hold h.mu.
func (h *handlerState) fingerprintHints() uint64 {
	if h.hints == nil || h.hints.Context == nil || h.hints.Context.SourceHints() == nil {
		return 0
	}

	const (
		fnvOffset uint64 = 14695981039346656037
		fnvPrime  uint64 = 1099511628211
	)

	hash := fnvOffset
	mix := func(v uint64) {
		hash = (hash ^ v) * fnvPrime
	}

	hints := h.hints.Context.SourceHints().All()
	mix(uint64(len(hints)))

	for _, hint := range hints {
		bounds := hint.Bounds()
		mix(uint64(uint32(bounds.Min.X)))
		mix(uint64(uint32(bounds.Min.Y)))
		mix(uint64(uint32(bounds.Max.X)))
		mix(uint64(uint32(bounds.Max.Y)))

		for _, char := range string(hint.Element().Role()) {
			mix(uint64(char))
		}
	}

	return hash
}
