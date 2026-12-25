//go:build !darwin && !linux && !windows

package ipc

import (
	"net"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// peerUID isn't implemented here. It errors, since a zero uid would read as
// root to authorizePeer.
func peerUID(_ *net.UnixConn) (uint32, error) {
	return 0, derrors.New(
		derrors.CodeNotSupported,
		"reading a socket peer's credentials is not implemented on this platform",
	)
}
