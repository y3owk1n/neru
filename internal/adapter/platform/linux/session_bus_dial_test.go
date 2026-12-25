//go:build linux

package linux

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// Test budgets: how long a caller waits on a dial that never returns, and how
// long a test waits on something immediate before calling it a hang.
const (
	dialTestBudget = 50 * time.Millisecond
	dialTestLimit  = 5 * time.Second
)

// wedgedConnect fakes a session bus that accepts and then stops answering. It
// signals each dial on dials and parks until release closes.
func wedgedConnect(dials chan<- struct{}, release <-chan struct{}) func() (*dbus.Conn, error) {
	return func() (*dbus.Conn, error) {
		dials <- struct{}{}

		<-release

		return nil, errNoBus
	}
}

// connectNothing returns neither a connection nor an error. godbus never does
// that, and the dialer treats it as a failure.
//
//nolint:nilnil // returning exactly that pair is what this stands for.
func connectNothing() (*dbus.Conn, error) {
	return nil, nil
}

// awaitDial waits for a dial to start, failing on timeout.
func awaitDial(t *testing.T, dials <-chan struct{}) {
	t.Helper()

	select {
	case <-dials:
	case <-time.After(dialTestLimit):
		t.Fatal("no dial was ever started")
	}
}

func TestSessionBusDialer_RefuseWhileStuck(t *testing.T) {
	release := make(chan struct{})
	defer close(release)

	dials := make(chan struct{}, 2)

	dialer := &sessionBusDialer{
		connect: wedgedConnect(dials, release),
		policy:  refuseWhileDialing,
	}

	stuck, cancelStuck := context.WithTimeout(context.Background(), dialTestBudget)
	defer cancelStuck()

	first := make(chan error, 1)

	go func() {
		_, err := dialer.dial(stuck)
		first <- err
	}()

	awaitDial(t, dials)

	second, cancelSecond := context.WithTimeout(context.Background(), dialTestBudget)
	defer cancelSecond()

	_, err := dialer.dial(second)
	if !errors.Is(err, errSessionBusDialInFlight) {
		t.Fatalf("a second dial while one is outstanding = %v, want errSessionBusDialInFlight", err)
	}

	select {
	case <-dials:
		t.Error("a refused caller started its own dial rather than being turned away")
	default:
	}

	err = <-first
	if !errors.Is(err, errSessionBusDialAbandoned) {
		t.Errorf(
			"the first dial = %v, want errSessionBusDialAbandoned once its context ran out",
			err,
		)
	}
}

func TestSessionBusDialer_SharedDial(t *testing.T) {
	release := make(chan struct{})
	dials := make(chan struct{}, 2)
	shared := openConn(t)

	dialer := &sessionBusDialer{
		policy: awaitTheDialInFlight,
		connect: func() (*dbus.Conn, error) {
			dials <- struct{}{}

			<-release

			return shared, nil
		},
	}

	results := make(chan *dbus.Conn, 2)

	share := func() {
		conn, err := dialer.dial(context.Background())
		if err != nil {
			results <- nil

			return
		}

		results <- conn
	}

	go share()

	// The first dial is parked before the second caller arrives. The second
	// always joins.
	awaitDial(t, dials)

	go share()

	awaitWaiters(t, dialer, 2)

	// Both callers wait on one attempt. Releasing it must return its connection
	// to both.
	close(release)

	for range 2 {
		select {
		case conn := <-results:
			if conn != shared {
				t.Errorf("a waiting caller got %v, want the connection the dial produced", conn)
			}
		case <-time.After(dialTestLimit):
			t.Fatal("a caller waiting on the outstanding dial was never answered")
		}
	}

	select {
	case <-dials:
		t.Error("a later caller started its own dial rather than sharing the outstanding one")
	default:
	}
}

func TestSessionBusDialer_AbandonedPrivate(t *testing.T) {
	release := make(chan struct{})
	dials := make(chan struct{}, 1)
	abandoned := openConn(t)

	dialer := &sessionBusDialer{
		policy: refuseWhileDialing,
		connect: func() (*dbus.Conn, error) {
			dials <- struct{}{}

			<-release

			return abandoned, nil
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), dialTestBudget)
	defer cancel()

	_, err := dialer.dial(ctx)
	if !errors.Is(err, errSessionBusDialAbandoned) {
		t.Fatalf("dial against a wedged bus = %v, want errSessionBusDialAbandoned", err)
	}

	awaitDial(t, dials)
	close(release)

	awaitClosed(t, abandoned)
}

func TestSessionBusDialer_AbandonedShared(t *testing.T) {
	release := make(chan struct{})
	dials := make(chan struct{}, 1)
	process := openConn(t)

	dialer := &sessionBusDialer{
		policy:      awaitTheDialInFlight,
		processWide: true,
		connect: func() (*dbus.Conn, error) {
			dials <- struct{}{}

			<-release

			return process, nil
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), dialTestBudget)
	defer cancel()

	_, err := dialer.dial(ctx)
	if !errors.Is(err, errSessionBusDialAbandoned) {
		t.Fatalf("dial against a wedged bus = %v, want errSessionBusDialAbandoned", err)
	}

	awaitDial(t, dials)
	close(release)

	// Wait for the abandoned dial to finish, without dialing again. A second
	// caller would join and take over the attempt. The disposal path would then
	// not run.
	awaitIdle(t, dialer)
	stayOpen(t, process)
}

func TestSessionBusDialer_EmptyResult(t *testing.T) {
	dialer := &sessionBusDialer{
		policy:  refuseWhileDialing,
		connect: connectNothing,
	}

	conn, err := dialer.dial(context.Background())
	if conn != nil {
		t.Error("dial handed back a nil connection as a success")
	}

	if !errors.Is(err, errSessionBusDialEmpty) {
		t.Errorf("dial = %v, want errSessionBusDialEmpty", err)
	}
}

func TestPrivateBusConnection_WedgedBus(t *testing.T) {
	release := make(chan struct{})
	defer close(release)

	dials := make(chan struct{}, 1)

	ctx, cancel := context.WithTimeout(context.Background(), dialTestBudget)
	defer cancel()

	conn, err := privateBusConnection(ctx, wedgedConnect(dials, release))
	if conn != nil {
		t.Error("privateBusConnection handed back a connection the dial never produced")
	}

	if !derrors.IsCode(err, derrors.CodeTimeout) {
		t.Errorf("privateBusConnection = %v (code %q), want %q",
			err, derrors.GetCode(err), derrors.CodeTimeout)
	}

	awaitDial(t, dials)
}

func TestPrivateBusConnection_AbsentBus(t *testing.T) {
	_, err := privateBusConnection(
		context.Background(),
		func() (*dbus.Conn, error) { return nil, errNoBus },
	)
	if !derrors.IsNotSupported(err) {
		t.Errorf("privateBusConnection = %v (code %q), want %q",
			err, derrors.GetCode(err), derrors.CodeNotSupported)
	}
}

func TestPrivateBusConnection_Concurrent(t *testing.T) {
	release := make(chan struct{})
	dials := make(chan struct{}, 2)

	// One connection per dial. A shared one would show up as the same pointer
	// twice.
	owned := make(chan *dbus.Conn, 2)
	for range 2 {
		owned <- openConn(t)
	}

	connect := func() (*dbus.Conn, error) {
		dials <- struct{}{}

		<-release

		select {
		case conn := <-owned:
			return conn, nil
		default:
			return nil, errNoBus
		}
	}

	results := make(chan *dbus.Conn, 2)

	for range 2 {
		go func() {
			conn, err := privateBusConnection(context.Background(), connect)
			if err != nil {
				results <- nil

				return
			}

			results <- conn
		}()
	}

	// Both dials must be outstanding at once, or a joining caller never starts a
	// second.
	awaitDial(t, dials)

	select {
	case <-dials:
	case <-time.After(dialTestLimit):
		t.Fatal("the second caller waited on the first caller's dial rather than starting its own")
	}

	close(release)

	first, second := awaitConn(t, results), awaitConn(t, results)
	if first == second {
		t.Error("two concurrent callers were handed one connection, which each of them closes")
	}
}

// awaitWaiters waits until want callers are waiting on the outstanding dial,
// so the release doesn't race their arrival.
func awaitWaiters(t *testing.T, dialer *sessionBusDialer, want int) {
	t.Helper()

	deadline := time.Now().Add(dialTestLimit)

	for time.Now().Before(deadline) {
		dialer.mu.Lock()

		holders := 0
		if dialer.inFlight != nil {
			holders = dialer.inFlight.holders
		}

		dialer.mu.Unlock()

		if holders == want {
			return
		}

		time.Sleep(time.Millisecond)
	}

	t.Fatalf("fewer than %d callers ever waited on the outstanding dial", want)
}

// awaitConn takes one connection off results, failing on nil or timeout.
func awaitConn(t *testing.T, results <-chan *dbus.Conn) *dbus.Conn {
	t.Helper()

	select {
	case conn := <-results:
		if conn == nil {
			t.Fatal("a caller was answered without a connection")
		}

		return conn
	case <-time.After(dialTestLimit):
		t.Fatal("a caller was never answered")

		return nil
	}
}

// awaitClosed waits for the dialer to close a connection only it holds. That
// happens on the dial goroutine, after the abandoning caller got its answer.
func awaitClosed(t *testing.T, conn *dbus.Conn) {
	t.Helper()

	deadline := time.Now().Add(dialTestLimit)

	for time.Now().Before(deadline) {
		if !conn.Connected() {
			return
		}

		time.Sleep(time.Millisecond)
	}

	t.Error("the connection nobody was left waiting for was never closed")
}

// stayOpen fails if conn closes within the window a wrongly closed one would.
// Closing an unowned outcome is the dial goroutine's first step.
func stayOpen(t *testing.T, conn *dbus.Conn) {
	t.Helper()

	deadline := time.Now().Add(dialTestBudget)

	for time.Now().Before(deadline) {
		if !conn.Connected() {
			t.Fatal("the process-wide connection was closed under the tray")
		}

		time.Sleep(time.Millisecond)
	}
}

// awaitIdle waits until no dial is outstanding, meaning the abandoned dial has
// decided what to do with its result.
func awaitIdle(t *testing.T, dialer *sessionBusDialer) {
	t.Helper()

	deadline := time.Now().Add(dialTestLimit)

	for time.Now().Before(deadline) {
		dialer.mu.Lock()
		outstanding := dialer.inFlight != nil
		dialer.mu.Unlock()

		if !outstanding {
			return
		}

		time.Sleep(time.Millisecond)
	}

	t.Fatal("the abandoned dial never finished")
}
