//go:build linux && !cgo

package linux

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// WarmEvdevProxy returns CodeNotSupported, since evdev needs cgo.
func WarmEvdevProxy(_ *zap.Logger) error {
	return derrors.New(
		derrors.CodeNotSupported,
		"Wayland keyboard capture requires CGO-enabled Linux builds",
	)
}
