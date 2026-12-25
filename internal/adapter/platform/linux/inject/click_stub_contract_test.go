//go:build linux

package inject_test

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/linux/inject"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

func TestMouseActions_NoBackend(t *testing.T) {
	t.Setenv("XDG_CURRENT_DESKTOP", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", "")

	// The backend is detected once per process and cached, so this branch can't
	// run on a session with a display server.
	if platform.DetectLinuxBackend() != platform.BackendUnknown {
		t.Skip("a display server backend was detected; the no-backend branch is unreachable here")
	}

	point := image.Pt(100, 100)

	tests := []struct {
		name string
		call func() error
	}{
		{"left click", func() error { return inject.ClickAtPoint(point, action.ButtonLeft, 0) }},
		{"right click", func() error { return inject.ClickAtPoint(point, action.ButtonRight, 0) }},
		{
			"middle click",
			func() error { return inject.ClickAtPoint(point, action.ButtonMiddle, 0) },
		},
		{
			"mouse down",
			func() error { return inject.MouseDownAtPoint(point, action.ButtonLeft, 0) },
		},
		{
			"mouse up at a point",
			func() error { return inject.MouseUpAtPoint(point, action.ButtonLeft, 0) },
		},
		{"mouse up", func() error { return inject.MouseUp(action.ButtonLeft) }},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			err := testCase.call()
			if !derrors.IsNotSupported(err) {
				t.Fatalf(
					"%s with no backend returned %v, want a CodeNotSupported error",
					testCase.name,
					err,
				)
			}
		})
	}
}
