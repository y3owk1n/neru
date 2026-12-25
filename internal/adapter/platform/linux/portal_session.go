//go:build linux

package linux

import (
	"context"
	"errors"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// Restore token policy. Uses a stored token to skip the consent prompt and
// decides what to do when it stops working. Kept apart from the D-Bus code so
// it tests without I/O. RemoteDesktop and ScreenCast share it.

// errPortalRequestCanceled means the user declined the consent dialog.
var errPortalRequestCanceled = errors.New("the portal consent request was canceled")

// errPortalFailureUnrelatedToGrant marks a handshake failure that isn't the
// stored token's fault, so the token is kept.
var errPortalFailureUnrelatedToGrant = errors.New(
	"the portal handshake failed for a reason unrelated to the stored grant",
)

// unrelatedError wraps errors matching errPortalFailureUnrelatedToGrant,
// keeping the wrapped message and derrors code.
type unrelatedError struct {
	err error
}

func (e unrelatedError) Error() string { return e.err.Error() }

func (e unrelatedError) Unwrap() error { return e.err }

func (e unrelatedError) Is(target error) bool { return target == errPortalFailureUnrelatedToGrant }

// unrelatedToStoredGrant marks err as not the stored token's fault. Use it for
// steps before the token is sent (dial, subscribe, CreateSession) and after
// Start. Failures in SelectDevices, SelectSources or Start count against the
// token, since one extra prompt beats never establishing a session.
func unrelatedToStoredGrant(err error) error {
	return unrelatedError{err: err}
}

// errPortalGrantYieldedNoDevices means a granted session brought up no input
// device. Retrying would only show another dialog.
var errPortalGrantYieldedNoDevices = errors.New(
	"the granted remote desktop session brought up no input device",
)

// errNoScreenCastConsent means no ScreenCast grant exists on a path that may
// not prompt, such as a capture before first approval. Only the permission
// request prompts.
var errNoScreenCastConsent = errors.New(
	"no screen-sharing consent has been granted to Neru yet",
)

// portalGrant is an established RemoteDesktop grant with its EIS socket and
// next restore token.
type portalGrant struct {
	// eisFD is the EIS socket. The caller owns it and hands it to libei.
	eisFD int
	// restoreToken restores this grant next start, empty if not persisted. A
	// credential, see portal_restore_token.go.
	restoreToken string
	// close ends the portal session and its connection. It leaves the EIS fd
	// to libei.
	close func()
}

// grantRestoreToken implements portalRestorableGrant.
func (g portalGrant) grantRestoreToken() string { return g.restoreToken }

// portalRestorableGrant exposes a grant's next restore token.
type portalRestorableGrant interface {
	grantRestoreToken() string
}

// establishPortalGrant opens a portal grant, at most twice. The first try
// sends the stored token. If that's refused, the token is dropped and one
// fresh try prompts. No third try, it would only stall startup.
//
// Always store the returned token. Using a token invalidates it.
func establishPortalGrant[T portalRestorableGrant](
	ctx context.Context,
	store restoreTokenStore,
	open func(ctx context.Context, restoreToken string) (T, error),
) (T, error) {
	var none T

	stored := store.load()

	grant, err := open(ctx, stored)
	if err == nil {
		persistRestoreToken(store, grant.grantRestoreToken())

		return grant, nil
	}

	// No token sent, or not the token's fault, so a retry won't help.
	if stored == "" || !storedGrantPresumedDead(err) {
		return none, err
	}

	// Token presumed revoked or expired. Drop it and prompt once.
	_ = store.clear()

	grant, err = open(ctx, "")
	if err != nil {
		return none, err
	}

	persistRestoreToken(store, grant.grantRestoreToken())

	return grant, nil
}

// restorePortalGrant opens a grant from the stored token and never prompts.
// The capture path uses it so hints never stall on a dialog. With no token,
// consent goes through SystemPort.RequestScreenCapturePermission.
//
// A refused token is dropped.
func restorePortalGrant[T portalRestorableGrant](
	ctx context.Context,
	store restoreTokenStore,
	open func(ctx context.Context, restoreToken string) (T, error),
) (T, error) {
	var none T

	stored := store.load()
	if stored == "" {
		return none, derrors.Wrap(
			errNoScreenCastConsent,
			derrors.CodeNotSupported,
			"the screen cannot be captured until screen sharing is approved once",
		)
	}

	grant, err := open(ctx, stored)
	if err != nil {
		if storedGrantPresumedDead(err) {
			_ = store.clear()
		}

		return none, err
	}

	persistRestoreToken(store, grant.grantRestoreToken())

	return grant, nil
}

// storedGrantPresumedDead reports whether a failure is the token's fault, so
// it gets dropped and the user prompted again. It's false for steps that
// never saw the token (see unrelatedToStoredGrant), a canceled dialog, a
// timeout, or an unreachable bus.
func storedGrantPresumedDead(err error) bool {
	switch {
	case errors.Is(err, errPortalFailureUnrelatedToGrant):
		return false
	case errors.Is(err, errPortalRequestCanceled):
		return false
	case derrors.IsCode(err, derrors.CodeTimeout), derrors.IsNotSupported(err):
		return false
	default:
		return true
	}
}

// promptingFallbackAllowed reports whether a failed handshake may retry with
// a consent dialog. Not after a cancel or a grant with no input device. A
// separate func since the fallback lives in untested cgo code.
func promptingFallbackAllowed(err error) bool {
	return !errors.Is(err, errPortalRequestCanceled) &&
		!errors.Is(err, errPortalGrantYieldedNoDevices)
}

// persistRestoreToken stores token, or clears the store if it's empty, since a
// spent token would only be refused. Write errors are ignored. The worst case
// is one prompt next start.
func persistRestoreToken(store restoreTokenStore, token string) {
	if token == "" {
		_ = store.clear()

		return
	}

	_ = store.save(token)
}
