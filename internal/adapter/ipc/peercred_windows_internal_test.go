//go:build windows

package ipc

import "testing"

// Windows checks the peer through the pipe's security descriptor before the
// connection exists. internal/ipcendpoint tests the descriptor in
// TestPipeSecurityDescriptor.
func TestAuthorizePeer_PipeDescriptor(t *testing.T) {
	t.Parallel()

	authErr := authorizePeer(nil)
	if authErr != nil {
		t.Fatalf("authorizePeer() error = %v, want the descriptor to have settled it", authErr)
	}
}
