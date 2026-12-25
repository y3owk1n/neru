//go:build !windows

package ipc

import (
	"net"
	"os"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// authorizePeer refuses a connection from another user. The socket's file
// permissions already do this. This kernel check backs them up for one
// getsockopt per connection.
func authorizePeer(connection net.Conn) error {
	unixConn, ok := connection.(*net.UnixConn)
	if !ok {
		return derrors.New(
			derrors.CodeIPCFailed,
			"IPC connection is not a unix socket, so its peer cannot be identified",
		)
	}

	uid, uidErr := peerUID(unixConn)
	if uidErr != nil {
		// Re-coded on purpose, even over CodeNotSupported. An unidentified
		// peer is refused, never degraded past.
		return derrors.Wrap(
			uidErr,
			derrors.CodeIPCFailed,
			"cannot read the credentials of the connecting process",
		)
	}

	if int(uid) != os.Getuid() {
		return derrors.Newf(
			derrors.CodeIPCFailed,
			"connecting process belongs to uid %d rather than to this user",
			uid,
		)
	}

	return nil
}
