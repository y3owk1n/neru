package ipc

import (
	"net"
	"testing"
	"time"

	"go.uber.org/zap"
)

// stuckListener never returns from Close until it is released.
type stuckListener struct {
	release chan struct{}

	// closed is closed when Close starts. It tells "gave up waiting" apart
	// from "never tried".
	closed chan struct{}
}

func newStuckListener() *stuckListener {
	return &stuckListener{
		release: make(chan struct{}),
		closed:  make(chan struct{}, 1),
	}
}

func (l *stuckListener) Accept() (net.Conn, error) {
	<-l.release

	return nil, net.ErrClosed
}

func (l *stuckListener) Close() error {
	l.closed <- struct{}{}

	<-l.release

	return nil
}

func (*stuckListener) Addr() net.Addr { return nil }

// promptListener closes immediately, and reports whether it was asked to.
type promptListener struct {
	closed bool
	err    error
}

func (*promptListener) Accept() (net.Conn, error) { return nil, net.ErrClosed }

func (l *promptListener) Close() error {
	l.closed = true

	return l.err
}

func (*promptListener) Addr() net.Addr { return nil }

// The Windows pipe listener can hang in Close when an aborting accept eats its
// close signal.
func TestServer_StopStuckListener(t *testing.T) {
	listener := newStuckListener()
	defer close(listener.release)

	server := &Server{listener: listener, logger: zap.NewNop()}

	stopped := make(chan error, 1)

	go func() {
		stopped <- server.Stop()
	}()

	select {
	case <-listener.closed:
	case <-time.After(time.Second):
		t.Fatal("Stop never tried to close the listener")
	}

	// Generous for slow machines. Only checks that Stop returns at all.
	limit := listenerCloseTimeout + 10*time.Second

	select {
	case stopErr := <-stopped:
		if stopErr != nil {
			t.Errorf("Stop() = %v, want nil after abandoning the listener", stopErr)
		}
	case <-time.After(limit):
		t.Fatalf("Stop did not return within %v; a daemon in this state cannot exit", limit)
	}
}

func TestServer_StopCloseFailure(t *testing.T) {
	tests := []struct {
		name     string
		closeErr error
	}{
		{"close succeeds", nil},
		{"close fails", net.ErrClosed},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			listener := &promptListener{err: testCase.closeErr}
			server := &Server{listener: listener, logger: zap.NewNop()}

			stopErr := server.Stop()
			if (stopErr != nil) != (testCase.closeErr != nil) {
				t.Errorf(
					"Stop() = %v, want the listener's close error %v",
					stopErr,
					testCase.closeErr,
				)
			}

			if !listener.closed {
				t.Error("Stop returned without closing the listener")
			}
		})
	}
}

// Shutdown calls Stop even on a server that failed before listening.
func TestServer_StopNoListener(t *testing.T) {
	server := &Server{logger: zap.NewNop()}

	stopErr := server.Stop()
	if stopErr != nil {
		t.Errorf("Stop() = %v, want nil when there is no listener", stopErr)
	}
}
