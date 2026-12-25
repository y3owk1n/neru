//go:build !darwin && !linux && !windows

package clipboard

import (
	"context"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// writeText is not supported here. No shipped target builds this file.
func writeText(_ context.Context, _ string) error {
	return derrors.New(
		derrors.CodeNotSupported,
		"copying to the clipboard is only supported on macOS, Linux and Windows",
	)
}
