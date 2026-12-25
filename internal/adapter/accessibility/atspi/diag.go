//go:build linux

package atspi

import (
	"context"
	"errors"
	"sync"

	"github.com/godbus/dbus/v5"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// atspiScanDiag rides on the scan context so D-Bus helpers can record a fatal
// failure (call timeout, closed connection, app left the bus). An empty scan
// then reports why. Per-node errors are ignored.
type atspiScanDiag struct {
	mu  sync.Mutex
	err error
}

// note records the first fatal error. Safe for concurrent use.
func (d *atspiScanDiag) note(err error) {
	d.mu.Lock()
	if d.err == nil {
		d.err = err
	}
	d.mu.Unlock()
}

// fatalErr returns the first fatal error, or nil. Call after the scan's
// goroutines join.
func (d *atspiScanDiag) fatalErr() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.err
}

// atspiScanDiagKey is the context key for the active scan's *atspiScanDiag.
type atspiScanDiagKey struct{}

// isScanFatalErr reports whether err fails the whole scan: a call deadline, a
// closed connection, or the app gone from the bus.
func isScanFatalErr(err error) bool {
	if err == nil {
		return false
	}

	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, dbus.ErrClosed) {
		return true
	}

	if dbusErr, ok := errors.AsType[dbus.Error](err); ok {
		switch dbusErr.Name {
		case atspiErrServiceUnknown, atspiErrNoReply, atspiErrDisconnected:
			return true
		}
	}

	return false
}

// noteCallErr records a fatal error on ctx's diagnostic, if attached.
func (c *Client) noteCallErr(ctx context.Context, err error) {
	if !isScanFatalErr(err) {
		return
	}

	if d, ok := ctx.Value(atspiScanDiagKey{}).(*atspiScanDiag); ok {
		d.note(err)
	}
}

// scanFailureError turns a fatal scan error into a user-facing error, telling
// a slow app from one that's gone.
func scanFailureError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return derrors.New(derrors.CodeTimeout,
			"AT-SPI element scan timed out (the app may be slow or "+
				"unresponsive to accessibility queries)")
	}

	return derrors.Wrap(err, derrors.CodeAccessibilityFailed,
		"AT-SPI element scan failed (the app may have exited or lost its "+
			"accessibility connection)")
}
