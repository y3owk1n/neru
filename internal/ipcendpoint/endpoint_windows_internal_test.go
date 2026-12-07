//go:build windows

package ipcendpoint

import (
	"context"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"
)

func TestDaemonPath_PerUser(t *testing.T) {
	t.Parallel()

	sid, sidErr := pipeIdentity()
	if sidErr != nil {
		t.Fatalf("pipeIdentity() error = %v", sidErr)
	}

	if !strings.HasPrefix(sid, "S-1-") {
		t.Fatalf("pipeIdentity() = %q, want a SID in string form", sid)
	}

	path := DaemonPath()
	if path == legacyPipePath {
		t.Fatalf("DaemonPath() = %s, want a name of this user's own", path)
	}

	if !strings.HasSuffix(path, sid) {
		t.Errorf("DaemonPath() = %s, want it to end in this user's SID %s", path, sid)
	}

	// A CLI deriving a different name would never find its daemon.
	if client := ClientPath(); client != path {
		t.Errorf("ClientPath() = %s, want the daemon's own endpoint %s", client, path)
	}
}

func TestPipeSecurityDescriptor(t *testing.T) {
	t.Parallel()

	const sid = "S-1-5-21-1-2-3-1001"

	descriptor := pipeSecurityDescriptor(sid)

	if !strings.HasPrefix(descriptor, "D:P(") {
		t.Errorf("descriptor = %q, want a protected DACL that inherits nothing", descriptor)
	}

	if !strings.Contains(descriptor, ";;;"+sid+")") {
		t.Errorf("descriptor = %q, want its only entry to name %s", descriptor, sid)
	}

	if strings.Count(descriptor, "(") != 1 {
		t.Errorf("descriptor = %q, want exactly one access-control entry", descriptor)
	}
}

// servePipe listens on path and accepts the one connection the test dials.
//
// The listener closes only after that accept returns. go-winio hangs in Close
// when it runs between an accept's closed check and its connect (ten minute
// timeouts on Windows CI).
func servePipe(t *testing.T, path string) {
	t.Helper()

	listener, listenErr := Listen(context.Background(), path)
	if listenErr != nil {
		t.Fatalf("Listen(%s) error = %v", path, listenErr)
	}

	accepted := make(chan net.Conn, 1)

	go func() {
		conn, _ := listener.Accept()
		accepted <- conn
	}()

	t.Cleanup(func() {
		// If the test never dialed, the accept is pending on an old connect, which
		// Close cancels cleanly. Only a fresh accept is unsafe.
		select {
		case conn := <-accepted:
			if conn != nil {
				_ = conn.Close()
			}
		case <-time.After(time.Second):
		}

		_ = listener.Close()
	})
}

func TestVerifyPipeServer_OtherUser(t *testing.T) {
	t.Parallel()

	sid, sidErr := pipeIdentity()
	if sidErr != nil {
		t.Fatalf("pipeIdentity() error = %v", sidErr)
	}

	path := pipePrefix + `-test-owner-` + strconv.Itoa(os.Getpid())
	servePipe(t, path)

	conn, dialErr := winio.DialPipeContext(context.Background(), path)
	if dialErr != nil {
		t.Fatalf("DialPipeContext(%s) error = %v", path, dialErr)
	}

	defer func() { _ = conn.Close() }()

	// Only this user can serve the pipe here, so the check is told to expect
	// someone else.
	const otherUser = "S-1-5-21-1-2-3-1001"

	refusal := verifyPipeServer(conn, path, otherUser)
	if refusal == nil {
		t.Fatal("verifyPipeServer() accepted a server that is not the expected user")
	}

	if !strings.Contains(refusal.Error(), "rather than to this user") {
		t.Errorf("refusal = %q, want the message the Unix client gives", refusal)
	}

	if !strings.Contains(refusal.Error(), sid) {
		t.Errorf("refusal = %q, want it to name the SID actually serving the pipe", refusal)
	}

	acceptErr := verifyPipeServer(conn, path, sid)
	if acceptErr != nil {
		t.Errorf("verifyPipeServer() error = %v for this user's own server", acceptErr)
	}
}
