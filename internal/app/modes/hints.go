package modes

import (
	"context"
	"image"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	domainHint "github.com/y3owk1n/neru/v2/internal/domain/hint"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// debugElapsed logs the duration since start with the given message.
func debugElapsed(logger *zap.Logger, start time.Time, msg string, fields ...zap.Field) {
	logger.Debug(msg, append(fields, zap.Duration("elapsed", time.Since(start)))...)
}

const (
	// HintTimeout is the timeout for hint operations.
	HintTimeout = 5 * time.Second
)

// filterHintsForScreen keeps hints whose element center is inside screenBounds
// and drops duplicate centers, since the overlay's incremental updates
// (NeruDrawIncrementHints) key on position.
func filterHintsForScreen(
	allHints []*domainHint.Interface,
	screenBounds image.Rectangle,
) []*domainHint.Interface {
	filtered := make([]*domainHint.Interface, 0, len(allHints))

	seenPositions := make(map[image.Point]struct{}, len(allHints))
	for _, hint := range allHints {
		hintBounds := hint.Element().Bounds()

		hintCenter := image.Point{
			X: hintBounds.Min.X + hintBounds.Dx()/2,
			Y: hintBounds.Min.Y + hintBounds.Dy()/2,
		}
		if !hintCenter.In(screenBounds) {
			continue
		}

		if _, exists := seenPositions[hintCenter]; exists {
			continue
		}

		seenPositions[hintCenter] = struct{}{}

		filtered = append(filtered, hint)
	}

	return filtered
}

// activateHintModeWithAction activates hints mode with the activation's flags.
func (h *handlerState) activateHintModeWithAction(activation modecmd.Activation) {
	// Start a new session, so a --repeat copy still running doesn't reopen its
	// own hints over these.
	if h.holdingLabelKeys() {
		h.modeSession++
	}

	h.activateHintModeInternal(activation)

	// Repeat is stored after activation, by which point the context exists.
	if activation.Repeat != nil && *activation.Repeat && h.hints != nil && h.hints.Context != nil {
		h.hints.Context.SetRepeat(true)
	}
}

// activateHintModeInternal validates the activation, collects and labels the
// elements, and puts the hints on screen.
func (h *handlerState) activateHintModeInternal(activation modecmd.Activation) {
	// Read before validation so a failed refresh can clean up.
	isRefresh := h.appState.CurrentMode() == domain.ModeHints

	// The hints are being replaced, so no label is pending after a search.
	h.hintLabelSelectionPending = false

	if isRefresh {
		h.cycleHintIndex = -1
	}

	// An open search belongs to the hints being replaced.
	if isRefresh && h.hints != nil && h.hints.Context != nil && h.hints.Context.SearchActive() {
		h.cancelHintSearch()
	}

	// The bundle ID is fetched after validation so a focused password field
	// costs no AX calls.
	actionEnum, activated := h.activateModeBase(
		domain.ModeNameHints,
		h.config.Hints.Enabled,
		action.TypeMoveMouse,
		"",
	)
	if !activated {
		h.abandonHintActivation(isRefresh)

		return
	}

	actionString := domain.ActionString(actionEnum)

	if isRefresh {
		// A refresh keeps the mode, tap and overlay so the old labels stay up
		// until the new set draws. Only indicator polling stops.
		h.stopIndicatorPolling()
	} else {
		// Keep the keyboard across the switch. The deferred release also runs on
		// each early return below, including the permission dialog path.
		defer h.exitModeForTransition()()
	}

	if actionString == domain.UnknownAction {
		h.logger.Warn("Unknown action string, ignoring")

		h.abandonHintActivation(isRefresh)

		return
	}

	// Read the screen under the mouse first, or the overlay opens on the one it
	// just left.
	var activeScreenBounds image.Rectangle

	if h.system != nil {
		b, err := h.system.ScreenBounds(h.ctx)
		if err == nil {
			activeScreenBounds = b
		} else if !derrors.IsNotSupported(err) {
			h.logger.Warn("Failed to get screen bounds for hints", zap.Error(err))
		}
	}

	h.setScreenBounds(activeScreenBounds)
	// Entering from idle, clear any leftover frame. A mode switch already did
	// and a refresh keeps its labels until the redraw.
	if !isRefresh {
		h.clearOverlayFrame()
	}

	if h.hints != nil && h.hints.Context != nil {
		applyHintFlags(h.hints.Context, activation, isRefresh)
	}

	// A separate short timeout so slow AX doesn't eat the generation budget.
	bundleCtx, bundleCancel := context.WithTimeout(h.ctx, 1*time.Second)
	bundleID, bundleIDErr := h.actionService.FocusedAppBundleID(bundleCtx)

	bundleCancel()

	if bundleIDErr != nil {
		h.logger.Debug("Failed to get focused app bundle ID for hint generation",
			zap.Error(bundleIDErr))
	}

	// Draw once, after screen filtering.
	ctx, cancel := context.WithTimeout(h.ctx, HintTimeout)
	defer cancel()

	activationStart := time.Now()

	overrides := h.resolveHintOverrides(activation)

	strategy := h.config.Hints.StrategyForApp(bundleID)
	if overrides.strategy != "" {
		strategy = overrides.strategy
	}

	if activation.Targets == nil && h.needsScreenCapturePermission(strategy) {
		// The dialog is modal and can't run under h.mu (SystemPort contract).
		// The activation resumes through outer once the user responds.
		h.requestScreenCapturePermissionAndResume(activation)

		return
	}

	if h.hints != nil && h.hints.Context != nil {
		captureScope := h.config.Hints.CaptureScopeForApp(bundleID)
		if overrides.captureScope != "" {
			captureScope = overrides.captureScope
		}

		h.hints.Context.SetActiveScan(strategy, captureScope)
	}

	var (
		domainHints    []*domainHint.Interface
		domainHintsErr error
	)

	// A capture that sees Neru's windows would read the old labels as targets,
	// so clear them first. A failed scan exits the mode.
	if isRefresh && activation.Targets == nil && readsScreen(strategy) &&
		h.hintService.CaptureShowsOwnWindows() {
		h.clearOverlayFrameForRedraw()
	}

	if activation.Targets != nil {
		domainHints, domainHintsErr = h.labelTargets(
			ctx, activation.Targets, bundleID, overrides.labelDirection,
		)
	} else {
		domainHints, domainHintsErr = h.hintService.GenerateHints(
			ctx,
			overrides.filterRoles,
			overrides.filterTextContains,
			bundleID,
			overrides.strategy,
			overrides.captureScope,
			overrides.labelDirection,
			overrides.splitWord,
		)
	}

	if domainHintsErr != nil {
		h.logger.Error(
			"Failed to show hints",
			zap.Error(domainHintsErr),
			zap.String("action", actionString),
		)

		// A failed auto refresh keeps the old hints. The watch still follows
		// the focused app so its next change retries.
		if h.autoRefreshScanning {
			h.watchUIForHints()
			h.startIndicatorPolling(domain.ModeHints)

			return
		}

		h.abandonHintActivation(isRefresh)

		return
	}

	debugElapsed(h.logger, activationStart, "Hints generated",
		zap.Int("total_hints", len(domainHints)))

	filteredHints := filterHintsForScreen(domainHints, activeScreenBounds)

	h.logger.Debug("Filtered hints by screen",
		zap.Int("total_hints", len(domainHints)),
		zap.Int("filtered_hints", len(filteredHints)),
		zap.String("screen_bounds", activeScreenBounds.String()))

	domainHints = filteredHints

	if len(domainHints) == 0 {
		h.logger.Warn("No hints generated for action", zap.String("action", actionString))

		// An empty auto refresh (a page mid-load) keeps the session. The watch
		// follows the focused app so its next change fills it.
		if h.autoRefreshScanning {
			h.publishEmptyHints()
			h.watchUIForHints()

			return
		}

		// Tell the caller nothing opened.
		message := "no hints found on this screen"
		if isRefresh {
			message += ", hints mode exited"
		}

		h.activationRefusal = derrors.New(derrors.CodeActionFailed, message)
		h.abandonHintActivation(isRefresh)

		return
	}

	hintCollection := domainHint.NewCollection(domainHints)

	// The manager is created once and reused. The router is rebuilt each time
	// to pick up exit keys from config.
	if h.hints.Context.Manager() == nil {
		manager := domainHint.NewManager(h.logger, &h.outer.mu)
		manager.SetUpdateCallback(h.drawHints)
		h.hints.Context.SetManager(manager)
	}

	// A refresh is already in the mode with the tap on. The overlay switches
	// when the Frame is drawn.
	if !isRefresh {
		h.enterMode(domain.ModeHints)
	} else {
		// The focused app may have changed (Cmd+Tab passthrough), so resync the
		// passthrough blacklist for its hotkey overrides.
		h.syncModifierPassthrough(domain.ModeHints)
	}

	h.hints.Context.SetRouter(domainHint.NewRouter(h.hints.Context.Manager(), h.logger))

	// Every activation, refresh included, re-shows the overlay (the user may be
	// on another display). Clearing the flag right before SetHints makes its
	// draw a full show.
	h.hintsFrameOnScreen = false

	setHintsErr := h.hints.Context.SetHints(hintCollection)
	if setHintsErr != nil {
		h.logger.Error("Failed to set hints in manager", zap.Error(setHintsErr))
		h.exitMode()

		return
	}

	fields := []zap.Field{
		zap.Duration("elapsed", time.Since(activationStart)),
		zap.Int("hint_count", len(domainHints)),
		zap.String("strategy", strategy),
	}
	if activation.Action != nil {
		fields = append(fields, zap.String("action", *activation.Action))
	}

	h.logger.Info("Hints mode activated", fields...)

	if activation.Search != nil && *activation.Search {
		err := h.startHintSearch(false)
		if err != nil {
			h.logger.Error("Failed to start hint search on activation", zap.Error(err))
		}
	}

	// Every activation, so the observer follows focus after a refresh.
	h.watchUIForHints()

	h.startIndicatorPolling(domain.ModeHints)
}

// needsScreenCapturePermission reports whether strategy reads the screen and
// the screen recording permission is missing.
func (h *handlerState) needsScreenCapturePermission(strategy string) bool {
	return readsScreen(strategy) && h.system != nil && !h.system.CheckScreenCapturePermission(h.ctx)
}

// readsScreen reports whether strategy finds its targets in a screen capture.
func readsScreen(strategy string) bool {
	switch strategy {
	case domain.StrategyVision, domain.StrategyContour, domain.StrategySegment:
		return true
	default:
		return false
	}
}

// requestScreenCapturePermissionAndResume shows the blocking permission dialog
// on a goroutine and re-enters through outer when answered. The mode session
// token lets the resume drop a consent that went stale meanwhile.
func (h *handlerState) requestScreenCapturePermissionAndResume(
	activation modecmd.Activation,
) {
	session := h.modeSession
	system := h.system
	ctx := h.ctx
	outer := h.outer

	go func() {
		consent := system.RequestScreenCapturePermission(ctx)
		outer.resumeHintActivationAfterPermission(consent, session, activation)
	}()
}

// resumeHintActivationAfterPermission handles the permission dialog's answer.
// Granted re-runs the whole activation, re-reading bounds, app and strategy.
// A consent from a stale mode session is dropped.
func (h *Handler) resumeHintActivationAfterPermission(
	consent ports.ScreenCaptureConsent,
	session uint64,
	activation modecmd.Activation,
) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.ctx.Err() != nil || h.modeSession != session {
		h.logger.Debug(
			"Dropping screen-capture consent: state changed while the permission dialog was open",
		)

		return
	}

	switch consent {
	case ports.ScreenCaptureQuit:
		h.shutdown()
	case ports.ScreenCaptureCanceled:
		// Canceled is also returned when the gate is unreachable (a stopped
		// xdg-desktop-portal on KDE), so log it.
		h.logger.Warn("Screen capture was not permitted, leaving hints mode")
		h.exitMode()
	case ports.ScreenCaptureGranted:
		// Granted should mean the check passes (SystemPort contract). If not,
		// retrying would loop on the dialog.
		if h.system != nil && !h.system.CheckScreenCapturePermission(h.ctx) {
			h.logger.Warn(
				"Screen-capture consent granted but the permission check still fails; not retrying",
			)

			return
		}

		h.activateHintModeInternal(activation)
	}
}
