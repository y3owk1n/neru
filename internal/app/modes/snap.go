package modes

import (
	"context"
	"image"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/services"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
	"github.com/y3owk1n/neru/v2/internal/domain/event"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// snapScope is where a snap searches from and within, read in one h.mu hold,
// plus what movedOnSince compares.
type snapScope struct {
	// region is the mode's narrowed area, valid when narrowed is set.
	region   image.Rectangle
	narrowed bool
	// selection is the mode's selection, valid when fromSelection is set.
	selection     image.Point
	fromSelection bool
	// overlayDrawn means a mode has something on screen a capture could see.
	overlayDrawn bool
	bare         bool
	// mode is the active mode's name for the select event.
	mode string

	// session, writes and holding are what movedOnSince compares.
	session uint64
	writes  uint64
	holding bool
}

// SnapOptions holds the options of `neru action snap`.
type SnapOptions struct {
	// Strategy overrides the hints strategy for the focused app.
	Strategy string
	// Roles and Text filter elements like hints --role and --text.
	Roles []string
	Text  []string
	// Direction, when Directed is set, steps to the next element that way.
	Direction domain.Direction
	Directed  bool
	// Bare ignores the mode's region and searches from the cursor.
	Bare bool
}

// SnapAction is the action name on a snap's select event.
const SnapAction = "snap"

// Snap moves the cursor to the nearest element hints would label, or the next
// one in a direction, and returns it.
//
// In a narrowed region it searches that region from the mode's selection, or
// the cursor if there is none. Otherwise, or with Bare, it searches the screen
// from the cursor. The mode's selection moves with the cursor, the mode stays
// open, and a select event reports it.
//
// The scan runs off h.mu. If the mode, region or selection moved meanwhile the
// snap is dropped. snapMu serializes snaps, since a held key's first press and
// repeat can overlap and land on the same element.
func (h *Handler) Snap(ctx context.Context, opts SnapOptions) (element.Target, error) {
	h.snapMu.Lock()
	defer h.snapMu.Unlock()

	scope := h.readSnapScope(opts.Bare)

	bundleCtx, bundleCancel := context.WithTimeout(ctx, 1*time.Second)
	bundleID, bundleIDErr := h.actionService.FocusedAppBundleID(bundleCtx)

	bundleCancel()

	if bundleIDErr != nil {
		h.logger.Debug("Failed to get focused app bundle ID for snap", zap.Error(bundleIDErr))
	}

	strategy, blocked := h.snapStrategy(bundleID, opts.Strategy)
	if blocked {
		h.requestScreenCapturePermission()

		return element.Target{}, errSnapNeedsScreenCapture
	}

	origin := scope.selection
	if !scope.fromSelection {
		cursor, err := h.actionService.CursorPositionForAction(ctx)
		if err != nil {
			return element.Target{}, err
		}

		origin = cursor
	}

	region, captureRegion := scope.region, scope.region
	if !scope.narrowed {
		screen, err := h.actionService.ScreenBounds(ctx)
		if err != nil {
			return element.Target{}, err
		}

		region, captureRegion = screen, image.Rectangle{}
	}

	scanCtx, cancel := context.WithTimeout(ctx, HintTimeout)
	defer cancel()

	elements, err := h.hintService.SnapCandidates(scanCtx, services.SnapScan{
		Roles:        opts.Roles,
		Text:         opts.Text,
		Strategy:     strategy,
		Region:       captureRegion,
		OverlayDrawn: scope.overlayDrawn,
		BundleID:     bundleID,
	})
	if err != nil {
		return element.Target{}, h.unlessMovedOn(scope, err)
	}

	target, found := element.Nearest(elements, origin, region)
	if opts.Directed {
		target, found = element.Toward(elements, origin, region, opts.Direction)
	}

	if !found {
		message := "no element to snap to"
		if opts.Directed {
			message = "no element to snap to " + opts.Direction.String() + " of the cursor"
		}

		return element.Target{}, h.unlessMovedOn(
			scope, derrors.New(derrors.CodeElementNotFound, message),
		)
	}

	if !h.placeSelectionForSnap(scope, target.Point) {
		return element.Target{}, errMovedOn
	}

	err = h.actionService.MoveCursorToPointAndWait(ctx, target.Point)
	if err != nil {
		return element.Target{}, err
	}

	h.events.Publish(event.Event{
		Name:   event.Select,
		Mode:   scope.mode,
		Action: SnapAction,
		Point:  target.Point,
	})

	return target, nil
}

// errSnapNeedsScreenCapture fails a capture strategy snap without screen
// recording permission.
var errSnapNeedsScreenCapture = derrors.New(
	derrors.CodeActionFailed,
	"screen recording is not permitted, so a capture strategy cannot scan",
)

// snapStrategy returns override, or the strategy configured for bundleID, and
// whether it needs screen recording permission that is missing. The scan uses
// this same strategy.
func (h *Handler) snapStrategy(bundleID, override string) (string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()

	strategy := h.config.Hints.StrategyForApp(bundleID)
	if override != "" {
		strategy = override
	}

	return strategy, h.needsScreenCapturePermission(strategy)
}

// askScreenCapturePermission opens the permission dialog on a goroutine and
// calls answered off h.mu with the choice. While a dialog is open, the latest
// caller gets its answer and no other dialog opens, since each one holds a
// thread.
func (h *Handler) askScreenCapturePermission(answered func(ports.ScreenCaptureConsent)) {
	if h.captureAnswer.Swap(&answered) != nil {
		return
	}

	system, ctx := h.system, h.ctx

	go func() {
		consent := system.RequestScreenCapturePermission(ctx)

		(*h.captureAnswer.Swap(nil))(consent)
	}()
}

// requestScreenCapturePermission opens the permission dialog for a snap or vim
// press that already failed, so a grant helps the next press. Quit shuts Neru
// down.
func (h *Handler) requestScreenCapturePermission() {
	h.askScreenCapturePermission(func(consent ports.ScreenCaptureConsent) {
		if consent != ports.ScreenCaptureQuit {
			return
		}

		h.mu.Lock()
		defer h.mu.Unlock()

		if h.ctx.Err() == nil {
			h.shutdown()
		}
	})
}

// readSnapScope reads what a snap needs from the active mode.
func (h *Handler) readSnapScope(bare bool) snapScope {
	h.mu.Lock()
	defer h.mu.Unlock()

	scope := snapScope{
		overlayDrawn: h.appState.CurrentMode() != domain.ModeIdle,
		mode:         h.CurrModeString(),
		bare:         bare,
		session:      h.modeSession,
	}

	tracker, tracks := activeModeExtension[selectionTracker](&h.handlerState)
	if tracks {
		scope.writes = tracker.SelectionWrites()
		_, scope.holding = tracker.SelectionPoint()
	}

	if bare {
		return scope
	}

	reporter, reports := activeModeExtension[selectionRegionReporter](&h.handlerState)
	if !reports {
		return scope
	}

	scope.region, scope.narrowed = reporter.SelectionRegion()
	if scope.narrowed && tracks {
		scope.selection, scope.fromSelection = tracker.SelectionPoint()
	}

	return scope
}

// errMovedOn fails a snap whose mode, region or selection moved during the
// scan.
var errMovedOn = derrors.New(derrors.CodeContextCanceled, "the mode moved on during the scan")

// unlessMovedOn returns err, or errMovedOn when the user moved on during the
// scan, so the rest of the binding doesn't act on a stale target.
func (h *Handler) unlessMovedOn(scope snapScope, err error) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.movedOnSince(scope) {
		return errMovedOn
	}

	return err
}

// placeSelectionForSnap moves the mode's selection to point, so a later click
// aims there even if the platform cursor lags. Returns false, moving nothing,
// when the user moved on during the scan.
func (h *Handler) placeSelectionForSnap(scope snapScope, point image.Point) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.movedOnSince(scope) {
		return false
	}

	tracker, tracks := activeModeExtension[selectionTracker](&h.handlerState)
	if tracks {
		tracker.PlaceSelectionPoint(point)
	}

	return true
}

// movedOnSince reports whether the mode, region or selection changed since
// scope was read. Region and holding are checked separately, since a reset,
// a subgrid backspace or a held glide clears the selection without a write.
// Caller must hold h.mu.
func (h *handlerState) movedOnSince(scope snapScope) bool {
	if h.modeSession != scope.session {
		return true
	}

	if !scope.bare {
		var region image.Rectangle

		narrowed := false

		reporter, reports := activeModeExtension[selectionRegionReporter](h)
		if reports {
			region, narrowed = reporter.SelectionRegion()
		}

		if narrowed != scope.narrowed || region != scope.region {
			return true
		}
	}

	tracker, tracks := activeModeExtension[selectionTracker](h)
	if !tracks {
		return false
	}

	_, holding := tracker.SelectionPoint()

	return tracker.SelectionWrites() != scope.writes || holding != scope.holding
}
