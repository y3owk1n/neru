//go:build integration && !windows

package ipc_test

import (
	"fmt"
	"os"
	"testing"
)

// TestMain moves the endpoint into a temp directory. NewServer clears the
// socket at DaemonPath and would unlink a running daemon's socket.
func TestMain(m *testing.M) {
	// t.TempDir isn't available here, and its names are too long for a socket
	// path.
	dir, err := os.MkdirTemp("", "neru")
	if err != nil {
		fmt.Fprintln(os.Stderr, "MkdirTemp:", err)
		os.Exit(1)
	}

	for _, key := range []string{"TMPDIR", "XDG_RUNTIME_DIR"} {
		setErr := os.Setenv(key, dir)
		if setErr != nil {
			fmt.Fprintln(os.Stderr, "Setenv:", setErr)
			os.Exit(1)
		}
	}

	code := m.Run()

	_ = os.RemoveAll(dir)

	os.Exit(code)
}
