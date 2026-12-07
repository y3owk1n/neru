//go:build integration && windows

package ipcendpoint

import (
	"context"
	"net"
	"testing"
	"time"
)

// Integration only, since serving the legacy name would answer other packages'
// no-daemon dials. Skips while a server is listening on this user's name.
func TestDial_PreviousName(t *testing.T) {
	ctx := context.Background()

	current, currentErr := Dial(ctx, net.Dialer{Timeout: time.Second}, DaemonPath())
	if currentErr == nil {
		_ = current.Close()

		t.Skip("something answers on this user's endpoint")
	}

	servePipe(t, legacyPipePath)

	conn, dialErr := Dial(ctx, net.Dialer{Timeout: time.Second}, DaemonPath())
	if dialErr != nil {
		t.Fatalf("Dial(%s) error = %v, want the old daemon's pipe", DaemonPath(), dialErr)
	}

	defer func() { _ = conn.Close() }()

	if got := conn.RemoteAddr().String(); got != legacyPipePath {
		t.Errorf(
			"Dial(%s) reached %s, want the previous name %s",
			DaemonPath(),
			got,
			legacyPipePath,
		)
	}
}
