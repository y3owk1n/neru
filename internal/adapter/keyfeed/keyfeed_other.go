//go:build !darwin && !linux && !windows

package keyfeed

import "github.com/y3owk1n/neru/v2/internal/derrors"

// postKey returns CodeNotSupported. No shipped target builds this. key_feed in
// ports.PlatformCapabilities reports stub.
func postKey(_ string) error {
	return derrors.New(
		derrors.CodeNotSupported,
		"key feeding is only supported on macOS, Linux and Windows",
	)
}
