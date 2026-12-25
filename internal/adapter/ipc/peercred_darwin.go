//go:build darwin

package ipc

import (
	"net"

	"golang.org/x/sys/unix"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// xucredVersion is XUCRED_VERSION from <sys/ucred.h>. Any other version is
// a layout this code can't read.
const xucredVersion = 0

// peerUID returns the peer's uid as the kernel recorded it at connect time,
// via LOCAL_PEERCRED.
func peerUID(connection *net.UnixConn) (uint32, error) {
	rawConn, rawErr := connection.SyscallConn()
	if rawErr != nil {
		return 0, rawErr
	}

	var (
		credentials *unix.Xucred
		sockoptErr  error
	)

	controlErr := rawConn.Control(func(fd uintptr) {
		credentials, sockoptErr = unix.GetsockoptXucred(
			int(fd),
			unix.SOL_LOCAL,
			unix.LOCAL_PEERCRED,
		)
	})
	if controlErr != nil {
		return 0, controlErr
	}

	if sockoptErr != nil {
		return 0, sockoptErr
	}

	if credentials.Version != xucredVersion {
		return 0, derrors.Newf(
			derrors.CodeIPCFailed,
			"peer credentials came back in layout version %d rather than %d",
			credentials.Version,
			xucredVersion,
		)
	}

	return credentials.Uid, nil
}
