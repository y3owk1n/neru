//go:build linux

package linux

import (
	"context"
	"image"
	"sync"
	"sync/atomic"
	"time"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// KDE screen capture reads the portal ScreenCast session over PipeWire, since
// KWin has no screencopy. Consent is asked once, only through
// SystemPort.RequestScreenCapturePermission, and kept as a restore token. A
// capture never prompts (restorePortalGrant).
//
// The session is reused. Each capture opens a fresh PipeWire connection and
// reads one frame, so nothing streams between captures.

// screenCastConsentTimeout caps the handshake that may prompt. It's long so the
// user can find and approve the dialog.
const screenCastConsentTimeout = 120 * time.Second

// screenCastRestoreTimeout caps a handshake that may not prompt.
const screenCastRestoreTimeout = 5 * time.Second

// screenCastRemoteTimeout caps OpenPipeWireRemote. The native frame wait has
// its own screenCaptureTimeoutMS.
const screenCastRemoteTimeout = screenCaptureTimeoutMS * time.Millisecond

// pipewireCaptureError rewords three statuses that captureError reports as
// CodeNotSupported. Through the portal they're PipeWire or frame failures, so
// they're CodeActionFailed and callers retry.
func pipewireCaptureError(status captureStatus) error {
	switch status {
	case captureStatusNoDisplay:
		return derrors.New(
			derrors.CodeActionFailed,
			"the screen-sharing session named a PipeWire connection Neru could not "+
				"open. Check that the pipewire service is running",
		)
	case captureStatusNoProtocol:
		return derrors.New(
			derrors.CodeActionFailed,
			"PipeWire refused the video stream the portal's screen-sharing session named",
		)
	case captureStatusFormat:
		return derrors.New(
			derrors.CodeActionFailed,
			"the PipeWire stream delivered a frame the portal's screen-sharing "+
				"session described in a layout Neru cannot read",
		)
	case captureStatusOK,
		captureStatusNoOutput,
		captureStatusRegion,
		captureStatusAlloc,
		captureStatusFailed,
		captureStatusTimeout:
		return captureError(status, captureLabelPortal)
	default:
		return captureError(status, captureLabelPortal)
	}
}

// screenCastState holds the ScreenCast grant. mu ranks below the mode
// handler's (internal/app/modes/AGENTS.md). Callers under `h.mu` must use
// TryLock, since the consent path holds mu through a dialog. Never call into
// the handler while holding mu.
type screenCastState struct {
	mu    sync.Mutex
	grant screenCastGrant
	// ready is written under mu and read lock free by screenCastConsentHeld.
	ready atomic.Bool
}

var globalScreenCastState = &screenCastState{}

// kdeCaptureRegion reads a resolved region through the ScreenCast session. The
// region must sit inside one monitor. Scaled outputs give physical pixels.
// Each step is capped by ctx and its own timeout. hideOverlay hides the
// overlay for the frame read only.
func kdeCaptureRegion(
	ctx context.Context,
	region image.Rectangle,
	hideOverlay bool,
) (*image.RGBA, error) {
	if !nativeBackendsCompiledIn {
		return nil, derrors.New(
			derrors.CodeNotSupported,
			"portal screen capture requires CGO-enabled Linux builds: frames arrive "+
				"over PipeWire, which is a native library",
		)
	}

	state := globalScreenCastState

	// The consent path can hold mu through a dialog. Waiting here would freeze
	// key handling.
	if !state.mu.TryLock() {
		return nil, derrors.New(
			derrors.CodeActionFailed,
			"the screen-sharing session is still being approved, so approve the "+
				"prompt, then try again",
		)
	}

	defer state.mu.Unlock()

	err := state.ensureLocked(ctx, screenCastRestoreTimeout, false)
	if err != nil {
		return nil, err
	}

	// Outputs can change while the grant lives. With no output list, streams
	// stay at the origin, which suits one monitor.
	outputs, _ := wlrootsScreenOutputs()

	stream, local, err := selectScreenCastStream(
		placeScreenCastStreams(state.grant.streams, outputs), region)
	if err != nil {
		return nil, err
	}

	remoteCtx, cancel := boundedByCaller(ctx, screenCastRemoteTimeout)
	defer cancel()

	remoteFD, err := state.grant.openPipeWire(remoteCtx)
	if err != nil {
		// The session is gone (revoked or compositor restarted). Drop it.
		state.resetLocked()

		return nil, err
	}

	return pipewireCaptureNode(
		ctx,
		remoteFD,
		stream.nodeID,
		local,
		stream.bounds.Dx(),
		stream.bounds.Dy(),
		hideOverlay,
		region,
	)
}

// boundedByCaller caps ctx at ceiling. It can only shorten the caller's budget.
func boundedByCaller(
	ctx context.Context,
	ceiling time.Duration,
) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, ceiling)
}

// ensureLocked sets up the grant if needed. Caller holds mu. Only the
// permission request sets allowPrompt, which may show the source picker.
func (s *screenCastState) ensureLocked(
	ctx context.Context,
	timeout time.Duration,
	allowPrompt bool,
) error {
	if s.ready.Load() {
		return nil
	}

	store, err := newFileRestoreTokenStore(screenCastTokenBase)
	if err != nil {
		return derrors.Wrap(
			err,
			derrors.CodeActionFailed,
			"could not resolve where to keep the ScreenCast portal grant",
		)
	}

	handshake, cancel := boundedByCaller(ctx, timeout)
	defer cancel()

	establish := restorePortalGrant[screenCastGrant]
	if allowPrompt {
		establish = establishPortalGrant[screenCastGrant]
	}

	grant, err := establish(handshake, store, openScreenCastSession)
	if err != nil {
		return screenCastSessionError(err)
	}

	s.grant = grant
	s.ready.Store(true)

	return nil
}

// resetLocked ends the grant and forgets it. The caller holds mu.
func (s *screenCastState) resetLocked() {
	if !s.ready.Load() {
		return
	}

	if s.grant.close != nil {
		s.grant.close()
	}

	s.grant = screenCastGrant{}
	s.ready.Store(false)
}

// screenCastSessionError wraps the portal's failure for the user. The restore
// token never appears in an error (portal_restore_token.go).
func screenCastSessionError(cause error) error {
	// No consent yet. The cause already says so.
	if derrors.IsNotSupported(cause) {
		return cause
	}

	return derrors.Wrap(
		cause,
		derrors.CodeActionFailed,
		"could not establish a screen-sharing session via the ScreenCast portal. "+
			"Approve the one-time screen-sharing prompt (KDE Plasma and COSMIC "+
			"read the screen through xdg-desktop-portal because their compositors "+
			"implement no screencopy protocol)",
	)
}

// screenCastConsentHeld reports whether a live session exists, so a capture
// needs no prompt. A stored token alone gives false, and the caller redeems
// it through RequestScreenCapturePermission. It runs under the mode handler's
// lock, so it never dials or locks. After Granted it must return true.
func screenCastConsentHeld() bool {
	return globalScreenCastState.ready.Load()
}

// requestScreenCastConsent sets up the ScreenCast grant, showing the source
// picker if no token is stored, and reports the result. Any failure reports
// Canceled, and the caller logs it (app/modes/hints.go). TryLock turns away a
// repeat activation while the picker is up.
func requestScreenCastConsent(ctx context.Context) ports.ScreenCaptureConsent {
	state := globalScreenCastState

	if !state.mu.TryLock() {
		return ports.ScreenCaptureCanceled
	}

	defer state.mu.Unlock()

	err := state.ensureLocked(ctx, screenCastConsentTimeout, true)
	if err != nil {
		return ports.ScreenCaptureCanceled
	}

	return ports.ScreenCaptureGranted
}
