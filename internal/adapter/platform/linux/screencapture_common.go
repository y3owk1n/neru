//go:build linux

package linux

import (
	"context"
	"image"
	"time"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// screenCaptureTimeoutMS bounds one Wayland capture so a hung compositor
// fails it. A real 4K grab takes tens of milliseconds.
const screenCaptureTimeoutMS = 2000

// captureBudgetMS returns the time left on ctx, capped at
// screenCaptureTimeoutMS. Floor is 1ms since C treats zero or less as "use the
// default".
func captureBudgetMS(ctx context.Context) int {
	budget := screenCaptureTimeoutMS

	deadline, hasDeadline := ctx.Deadline()
	if hasDeadline {
		budget = min(budget, int(time.Until(deadline).Milliseconds()))
	}

	return max(budget, 1)
}

// captureCanceled returns a canceled capture error if ctx is done. Checked
// again once the overlay is hidden, since waiting on its render lock can
// outlast the deadline.
func captureCanceled(ctx context.Context) error {
	err := ctx.Err()
	if err != nil {
		return derrors.Wrap(err, derrors.CodeContextCanceled, "screen capture canceled")
	}

	return nil
}

// captureStatus mirrors the NERU_CAPTURE_* codes in screencapture.h so
// captureError is testable without cgo. screencapture_cgo.go fails to compile
// if they drift.
type captureStatus int

const (
	captureStatusOK captureStatus = iota
	captureStatusNoDisplay
	captureStatusNoProtocol
	captureStatusNoOutput
	captureStatusRegion
	captureStatusFormat
	captureStatusAlloc
	captureStatusFailed
	captureStatusTimeout
)

// captureError maps a native capture status to a derrors error. what names
// the display server. Permanent failures are CodeNotSupported so callers
// degrade and don't retry.
func captureError(status captureStatus, what string) error {
	switch status {
	case captureStatusNoDisplay:
		return derrors.New(
			derrors.CodeNotSupported,
			"screen capture is unavailable: could not connect to "+what,
		)
	case captureStatusNoProtocol:
		return derrors.New(
			derrors.CodeNotSupported,
			what+" does not implement wlr-screencopy-unstable-v1, the protocol Neru "+
				"captures the screen with",
		)
	case captureStatusFormat:
		return derrors.New(
			derrors.CodeNotSupported,
			what+" offered a pixel format Neru cannot read",
		)
	case captureStatusNoOutput:
		return derrors.New(
			derrors.CodeActionFailed,
			"no output of "+what+" covers the requested region",
		)
	case captureStatusRegion:
		return derrors.New(
			derrors.CodeActionFailed,
			"the requested capture region is empty or lies outside the screen",
		)
	case captureStatusAlloc:
		return derrors.New(
			derrors.CodeInternal,
			"could not allocate a buffer for the screen capture",
		)
	case captureStatusTimeout:
		return derrors.New(
			derrors.CodeActionFailed,
			what+" did not answer the screen capture in time",
		)
	case captureStatusOK, captureStatusFailed:
		return derrors.New(
			derrors.CodeActionFailed,
			what+" failed to capture the screen",
		)
	default:
		return derrors.New(
			derrors.CodeActionFailed,
			what+" failed to capture the screen",
		)
	}
}

// Display server names for captureError. KDE captures through the portal,
// so it gets the portal label.
const (
	captureLabelXServer    = "the X server"
	captureLabelCompositor = "this Wayland compositor"
	captureLabelPortal     = "the screen-sharing portal"
)

// CaptureScreenRegion returns the pixels inside region (global coordinates)
// as RGBA. The zero rect means the screen under the cursor. Callers usually
// pass the focused window, since a full 4K read is slow.
//
// The result is exactly region, starting at (0, 0). Regions off screen or
// spanning two Wayland monitors fail. Scaled Wayland outputs return physical
// pixels, so the image may be larger than region.
//
// backend is NewSystemAdapter's label. X11 reads the root window, wlroots uses
// wlr-screencopy, KDE reads a portal PipeWire stream. Others get
// CodeNotSupported.
//
// Runs under the mode handler's lock and the overlay's render lock. KDE and
// wlroots get the rest of ctx, capped at screenCaptureTimeoutMS. X11's
// XGetImage can't be canceled, so ctx is only checked. See
// internal/app/modes/AGENTS.md.
//
// Native buffers are wiped. Callers must never log the image, derive log text
// from it, write it to disk, or keep it past the detection that asked for it.
func CaptureScreenRegion(
	ctx context.Context,
	backend string,
	region image.Rectangle,
) (*image.RGBA, error) {
	return captureScreenRegion(ctx, backend, region, true)
}

// CaptureScreenRegionWithOverlay is CaptureScreenRegion without hiding the
// overlay, so it doesn't blink. For comparing captures where the overlay
// doesn't change, such as vim mode waiting for a scroll to finish.
func CaptureScreenRegionWithOverlay(
	ctx context.Context,
	backend string,
	region image.Rectangle,
) (*image.RGBA, error) {
	return captureScreenRegion(ctx, backend, region, false)
}

// captureScreenRegion captures region, hiding the overlay if hideOverlay is
// set.
func captureScreenRegion(
	ctx context.Context,
	backend string,
	region image.Rectangle,
	hideOverlay bool,
) (*image.RGBA, error) {
	err := ctx.Err()
	if err != nil {
		return nil, derrors.Wrap(err, derrors.CodeContextCanceled, "screen capture canceled")
	}

	if backend == backendX11 {
		resolved, err := resolveCaptureRegion(region, x11ActiveScreenBounds)
		if err != nil {
			return nil, err
		}

		return withOwnWindowsHidden(hideOverlay, resolved, func() (*image.RGBA, error) {
			err := captureCanceled(ctx)
			if err != nil {
				return nil, err
			}

			return x11CaptureRegion(resolved)
		})
	}

	// Check KDE and COSMIC before wlroots. They share its wl_output stack but
	// have no screencopy, so they capture through the portal.
	if backendCapturesViaPortal(backend) {
		resolved, err := resolveCaptureRegion(region, wlrootsScreenBounds)
		if err != nil {
			return nil, err
		}

		return kdeCaptureRegion(ctx, resolved, hideOverlay)
	}

	if backendUsesWlrClientStack(backend) {
		resolved, err := resolveCaptureRegion(region, wlrootsScreenBounds)
		if err != nil {
			return nil, err
		}

		return withOwnWindowsHidden(hideOverlay, resolved, func() (*image.RGBA, error) {
			err := captureCanceled(ctx)
			if err != nil {
				return nil, err
			}

			return wlrootsCaptureRegion(resolved, captureBudgetMS(ctx))
		})
	}

	return nil, derrors.New(derrors.CodeNotSupported, unsupportedCaptureBackend(backend))
}

// ScreenCaptureSupported reports whether backend has a capture path, without
// capturing, for the vision health check. It returns the CodeNotSupported
// error a capture would. It only checks the label. KDE consent is
// SystemPort.CheckScreenCapturePermission's job.
func ScreenCaptureSupported(backend string) error {
	err := captureBuilt()
	if err != nil {
		return err
	}

	if backend == backendX11 || backendUsesWlrClientStack(backend) {
		return nil
	}

	return derrors.New(derrors.CodeNotSupported, unsupportedCaptureBackend(backend))
}

// unsupportedCaptureBackend phrases the unsupported backend error, telling an
// unsupported compositor apart from no session.
func unsupportedCaptureBackend(backend string) string {
	// "unknown" means detection found nothing, "" means it hasn't run. Both
	// mean no session.
	if backend == "" || backend == backendUnknown {
		return "screen capture is unavailable: no display backend detected. " +
			"Start a session under X11 or a Wayland compositor"
	}

	return "screen capture is not implemented on linux backend " + backend +
		" (supported backends are x11, wayland-wlroots, wayland-kde, wayland-cosmic and wayland-gnome)"
}

// resolveCaptureRegion returns the rect to pass to a native backend. Only the
// zero rect means the active screen. An empty region is refused, never widened
// to the whole screen.
func resolveCaptureRegion(
	region image.Rectangle,
	activeScreen func() (image.Rectangle, error),
) (image.Rectangle, error) {
	if region != (image.Rectangle{}) {
		canonical := region.Canon()
		if canonical.Empty() {
			return image.Rectangle{}, derrors.Newf(
				derrors.CodeActionFailed,
				"the requested capture region %v is empty, and it will not be widened to the whole screen",
				region,
			)
		}

		return canonical, nil
	}

	bounds, err := activeScreen()
	if err != nil {
		return image.Rectangle{}, err
	}

	bounds = bounds.Canon()
	if bounds.Empty() {
		return image.Rectangle{}, derrors.New(
			derrors.CodeActionFailed,
			"the active screen reports empty bounds, so there is nothing to capture",
		)
	}

	return bounds, nil
}
