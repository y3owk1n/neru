//go:build windows && !amd64

package windows

import (
	"errors"

	"golang.org/x/sys/windows"
)

// DirectComposition is amd64 only. Direct2D takes floats, and Go's stdcall shim
// mirrors integer arguments into float registers only on amd64
// (overlay_dcomp_amd64.go). Other architectures draw with GDI. Status lives in
// docs/reference/platform-support.md.

var errDCompUnavailable = errors.New(
	"directcomposition overlay is only built for windows/amd64",
)

func dcompUnavailable() error { return errDCompUnavailable }

func newDCompSurface(windows.HWND, int, int) (overlaySurface, error) {
	return nil, errDCompUnavailable
}
