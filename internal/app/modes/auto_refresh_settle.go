// Settle recheck. Web content often keeps rendering without posting
// accessibility notifications, so a scan can catch a page mid-render or miss
// part of a change. After each automatic scan, a settle session checks the
// page again on a timer and compares fingerprints of the hint sets. While
// nothing changes, the wait between checks grows toward a cap. When something
// changes, the wait drops back to a floor, and that floor rises under
// sustained changes, so a page that never stops changing is followed at a
// bounded rate. The session ends once the wait is at the cap and a few checks
// in a row find nothing, or when a new notification hands scheduling back to
// the debounce. The state lives on hintAutoRefresh in auto_refresh.go.

package modes

import (
	"time"

	"github.com/y3owk1n/neru/internal/domain"
)

// Pacing for the settle recheck. The wait starts at the base interval and
// grows by the growth factor while checks find nothing, up to the max
// interval. At the max, the session ends after the stable-scan count of
// unchanged checks. A changed check resets the wait to the floor. The floor
// stays at the base interval for the first free-fast-check changes and then
// grows by the same factor, up to the floor cap.
const (
	autoRefreshSettleBaseInterval      = 250 * time.Millisecond
	autoRefreshSettleMaxInterval       = 5 * time.Second
	autoRefreshSettleGrowthFactor      = 1.6
	autoRefreshSettleStableScansToStop = 2
	autoRefreshSettleFreeFastChecks    = 4
	autoRefreshSettleFloorCap          = 2 * time.Second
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

// runSettleCheck runs one check of the settle session: it scans again and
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

	autoRefresh := h.autoRefresh

	autoRefresh.mu.Lock()
	defer autoRefresh.mu.Unlock()

	if !stillHints || !autoRefresh.armed {
		autoRefresh.stopSettleLocked()

		return
	}

	changed := fingerprint != autoRefresh.lastFingerprint
	autoRefresh.lastFingerprint = fingerprint

	if autoRefresh.advanceSettleLocked(changed) {
		autoRefresh.stopSettleLocked()

		return
	}

	autoRefresh.armTimerLocked(autoRefresh.interval)
}

// beginSettleLocked resets the settle state to the start of a session, with
// fingerprint as the baseline. Caller must hold mu.
func (ar *hintAutoRefresh) beginSettleLocked(fingerprint uint64) {
	ar.settling = true
	ar.lastFingerprint = fingerprint
	ar.floor = autoRefreshSettleBaseInterval
	ar.changedCount = 0
	ar.interval = autoRefreshSettleBaseInterval
	ar.stableAtCap = 0
}

// advanceSettleLocked updates the wait after a settle check and reports
// whether the session is finished. Caller must hold mu.
func (ar *hintAutoRefresh) advanceSettleLocked(changed bool) bool {
	switch {
	case changed:
		ar.changedCount++
		if ar.changedCount > autoRefreshSettleFreeFastChecks {
			ar.floor = growSettleWait(ar.floor, autoRefreshSettleFloorCap)
		}

		ar.interval = ar.floor
		ar.stableAtCap = 0
	case ar.interval >= autoRefreshSettleMaxInterval:
		ar.stableAtCap++
	default:
		ar.interval = growSettleWait(ar.interval, autoRefreshSettleMaxInterval)
	}

	return ar.interval >= autoRefreshSettleMaxInterval &&
		ar.stableAtCap >= autoRefreshSettleStableScansToStop
}

// stopSettleLocked ends the settle session and cancels the timer. Bumping the
// generation invalidates a fire that already left its timer. Caller must hold
// mu.
func (ar *hintAutoRefresh) stopSettleLocked() {
	ar.timerGen++
	ar.settling = false
	ar.interval = 0
	ar.stableAtCap = 0
	ar.floor = 0
	ar.changedCount = 0

	if ar.timer != nil {
		ar.timer.Stop()
		ar.timer = nil
	}
}

// growSettleWait grows a settle wait by the growth factor, clamped to limit.
func growSettleWait(current, limit time.Duration) time.Duration {
	return min(time.Duration(float64(current)*autoRefreshSettleGrowthFactor), limit)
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
