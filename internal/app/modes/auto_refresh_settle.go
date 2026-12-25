// Settle recheck. Web content keeps rendering without posting AX
// notifications, so after each automatic scan a few rechecks on a growing
// timer compare hint fingerprints. It stops at the first unchanged check,
// after autoRefreshSettleChecks, or on a new notification. Each check walks
// the tree under h.mu, so the session stays short. State lives on
// hintAutoRefresh in auto_refresh.go.

package modes

import (
	"time"

	"github.com/y3owk1n/neru/v2/internal/domain"
)

// Settle recheck pacing. The checks land about 0.25, 0.65 and 1.3 s after the
// scan.
const (
	autoRefreshSettleBaseInterval = 250 * time.Millisecond
	autoRefreshSettleGrowthFactor = 1.6
	autoRefreshSettleChecks       = 3
)

// beginSettle starts a settle session after an automatic scan. Caller must
// hold h.mu.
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

// runSettleCheck rescans and compares the hint set with the last check's. Only
// changed hints redraw. Caller must hold h.mu.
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

	// A change during the scan ended this settle and armed the debounce.
	// Stopping here would cancel that timer.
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

// beginSettleLocked starts a settle session with fingerprint as the baseline.
// Caller must hold mu.
func (ar *hintAutoRefresh) beginSettleLocked(fingerprint uint64) {
	ar.settling = true
	ar.lastFingerprint = fingerprint
	ar.interval = autoRefreshSettleBaseInterval
	ar.checksLeft = autoRefreshSettleChecks
}

// advanceSettleLocked counts a check and reports whether the session is done
// (nothing changed or no checks left). Otherwise it grows the wait. Caller
// must hold mu.
func (ar *hintAutoRefresh) advanceSettleLocked(changed bool) bool {
	ar.checksLeft--
	if !changed || ar.checksLeft == 0 {
		return true
	}

	ar.interval = time.Duration(float64(ar.interval) * autoRefreshSettleGrowthFactor)

	return false
}

// stopSettleLocked ends the settle session and cancels the timer. The
// generation bump makes a fire already in flight do nothing. Caller must hold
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

// fingerprintHints hashes the hint set's bounds and roles so two scans can be
// compared. Caller must hold h.mu.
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
