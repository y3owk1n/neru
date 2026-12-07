//go:build windows

package ipc

import "net"

// authorizePeer is a no-op on Windows. The pipe's DACL allows only this
// user's SID (internal/ipcendpoint/endpoint_windows.go), so the kernel already
// checked the peer before Accept.
func authorizePeer(_ net.Conn) error {
	return nil
}
