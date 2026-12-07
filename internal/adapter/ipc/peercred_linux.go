//go:build linux

package ipc

import (
	"net"

	"golang.org/x/sys/unix"
)

// peerUID returns the peer's uid as the kernel recorded it at connect time,
// via SO_PEERCRED.
func peerUID(connection *net.UnixConn) (uint32, error) {
	rawConn, rawErr := connection.SyscallConn()
	if rawErr != nil {
		return 0, rawErr
	}

	var (
		credentials *unix.Ucred
		sockoptErr  error
	)

	controlErr := rawConn.Control(func(fd uintptr) {
		credentials, sockoptErr = unix.GetsockoptUcred(
			int(fd),
			unix.SOL_SOCKET,
			unix.SO_PEERCRED,
		)
	})
	if controlErr != nil {
		return 0, controlErr
	}

	if sockoptErr != nil {
		return 0, sockoptErr
	}

	return credentials.Uid, nil
}
