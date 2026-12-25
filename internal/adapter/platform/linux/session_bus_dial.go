//go:build linux

package linux

import (
	"context"
	"errors"
	"sync"

	"github.com/godbus/dbus/v5"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// Bounded session bus dial. godbus's dial takes no context and can't be
// canceled, so it runs on a goroutine the caller can abandon.

// sessionBusDialPolicy decides what a caller gets while a dial is running.
type sessionBusDialPolicy int

const (
	// refuseWhileDialing turns the caller away at once. The portal path uses it
	// because input arrives there while Neru holds the keyboard grab. A wedged
	// bus would leak a goroutine and connection per keypress.
	refuseWhileDialing sessionBusDialPolicy = iota
	// awaitTheDialInFlight has the caller wait for the running dial and share
	// its result.
	awaitTheDialInFlight
)

// Ways a dial ends without a connection. Each caller words them for the user
// (portalBusConnection, privateBusConnection, the notifier in
// system_notifications.go).
var (
	// errSessionBusDialInFlight means a dial was running and the policy is
	// refuseWhileDialing.
	errSessionBusDialInFlight = errors.New("a session-bus dial is already outstanding")
	// errSessionBusDialAbandoned means ctx ran out first. The dial keeps going
	// and its connection is disposed of.
	errSessionBusDialAbandoned = errors.New("the session-bus dial outlasted the caller")
	// errSessionBusDialEmpty means the dial returned a nil connection and nil
	// error.
	errSessionBusDialEmpty = errors.New("the session-bus dial produced no connection")
)

// ConnectSessionBus opens a private session bus connection bounded by ctx.
// The caller closes it. The theme observer uses it so a wedged bus can't
// hold up startup. On error, carry on without a bus.
func ConnectSessionBus(ctx context.Context) (*dbus.Conn, error) {
	return privateBusConnection(ctx, connectPrivateSessionBus)
}

// privateBusConnection dials one bounded connection for the caller to close
// and formats its errors. The dialer is per call. Callers never share a
// connection they'd each close.
func privateBusConnection(
	ctx context.Context,
	connect func() (*dbus.Conn, error),
) (*dbus.Conn, error) {
	dialer := &sessionBusDialer{
		connect: connect,
		// Has no effect with one caller.
		policy: awaitTheDialInFlight,
	}

	conn, err := dialer.dial(ctx)

	switch {
	case err == nil:
		return conn, nil
	case errors.Is(err, errSessionBusDialAbandoned):
		return nil, derrors.Wrap(
			ctx.Err(),
			derrors.CodeTimeout,
			"the D-Bus session bus did not accept a connection in time",
		)
	default:
		return nil, derrors.Wrap(err, derrors.CodeNotSupported, "no reachable D-Bus session bus")
	}
}

// connectPrivateSessionBus opens a private session bus connection, separate
// from the shared dbus.SessionBus, so the caller may close it.
func connectPrivateSessionBus() (*dbus.Conn, error) {
	return dbus.ConnectSessionBus()
}

// sessionBusDialer runs at most one session bus dial at a time and bounds it
// by each caller's ctx.
type sessionBusDialer struct {
	// connect does the dial. Callers pick a private or shared connection, and
	// tests fake a wedged bus.
	connect func() (*dbus.Conn, error)

	policy sessionBusDialPolicy

	// processWide means connect returns the shared connection. An abandoned
	// shared connection stays open (the tray uses it), a private one is closed.
	processWide bool

	mu       sync.Mutex
	inFlight *sessionBusDial
}

// sessionBusDial is one dial attempt. conn and err are written before done
// closes and read only after.
type sessionBusDial struct {
	done chan struct{}
	conn *dbus.Conn
	err  error

	// holders counts callers waiting on or holding the connection, guarded by
	// the dialer's mu. Zero means the connection is orphaned.
	holders int
}

// dial returns a session bus connection or an error, never blocking past ctx.
// The caller either gets the connection or releases its hold.
func (d *sessionBusDialer) dial(ctx context.Context) (*dbus.Conn, error) {
	attempt, err := d.begin()
	if err != nil {
		return nil, err
	}

	select {
	case <-attempt.done:
	case <-ctx.Done():
		d.release(attempt)

		return nil, errSessionBusDialAbandoned
	}

	if attempt.err == nil && attempt.conn != nil {
		return attempt.conn, nil
	}

	d.release(attempt)

	if attempt.err != nil {
		return nil, attempt.err
	}

	return nil, errSessionBusDialEmpty
}

// begin joins the running dial or starts one. With refuseWhileDialing it
// refuses to join.
func (d *sessionBusDialer) begin() (*sessionBusDial, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.inFlight != nil {
		if d.policy == refuseWhileDialing {
			return nil, errSessionBusDialInFlight
		}

		d.inFlight.holders++

		return d.inFlight, nil
	}

	attempt := &sessionBusDial{done: make(chan struct{}), holders: 1}
	d.inFlight = attempt

	go d.run(attempt)

	return attempt, nil
}

// run does the dial and publishes the result. inFlight clears when connect
// returns, so an open consent dialog blocks nothing.
func (d *sessionBusDialer) run(attempt *sessionBusDial) {
	conn, err := d.connect()

	d.mu.Lock()

	attempt.conn, attempt.err = conn, err
	orphaned := attempt.holders == 0

	d.inFlight = nil

	d.mu.Unlock()

	// Outside mu, which a caller holding the keyboard grab may need.
	if orphaned {
		d.discard(conn)
	}

	close(attempt.done)
}

// release drops one caller's hold and discards the connection if it was the
// last. A dial still running is discarded by run.
func (d *sessionBusDialer) release(attempt *sessionBusDial) {
	d.mu.Lock()

	attempt.holders--
	orphaned := attempt.holders == 0
	conn := attempt.conn

	d.mu.Unlock()

	if orphaned {
		d.discard(conn)
	}
}

// discard closes an orphaned connection. The shared one stays open since the
// tray's StatusNotifierItem uses it.
func (d *sessionBusDialer) discard(conn *dbus.Conn) {
	if conn == nil || d.processWide {
		return
	}

	_ = conn.Close()
}
