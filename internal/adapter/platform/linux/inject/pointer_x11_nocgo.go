//go:build linux && !cgo

package inject

import (
	"image"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/scrollanim"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

func x11MoveMouseToPoint(point image.Point) error {
	return derrors.Newf(
		derrors.CodeNotSupported,
		"X11 mouse movement requires CGO-enabled Linux builds (requested point %v)",
		point,
	)
}

func x11ClickAtPoint(
	point image.Point,
	button action.MouseButton,
	modifiers action.Modifiers,
) error {
	_, _ = point, modifiers
	return derrors.Newf(
		derrors.CodeNotSupported,
		"X11 %s click requires CGO-enabled Linux builds",
		button,
	)
}

func x11MouseDownAtPoint(
	point image.Point,
	button action.MouseButton,
	modifiers action.Modifiers,
) error {
	_, _, _ = point, button, modifiers
	return derrors.New(
		derrors.CodeNotSupported,
		"X11 mouse down requires CGO-enabled Linux builds",
	)
}

func x11MouseUpAtPoint(
	point image.Point,
	button action.MouseButton,
	modifiers action.Modifiers,
) error {
	_, _, _ = point, button, modifiers
	return derrors.New(
		derrors.CodeNotSupported,
		"X11 mouse up requires CGO-enabled Linux builds",
	)
}

func x11MouseUp(button action.MouseButton, modifiers action.Modifiers) error {
	_, _ = button, modifiers
	return derrors.New(
		derrors.CodeNotSupported,
		"X11 mouse up requires CGO-enabled Linux builds",
	)
}

// x11ScrollBackendAvailable refuses before the animator starts, so a
// CGO_ENABLED=0 build doesn't report a scroll that moved nothing.
func x11ScrollBackendAvailable() error {
	return derrors.New(
		derrors.CodeNotSupported,
		"X11 scroll requires CGO-enabled Linux builds",
	)
}

func newX11ScrollSession(modifiers action.Modifiers) (scrollanim.Session, error) {
	_ = modifiers

	return nil, x11ScrollBackendAvailable()
}

func x11ScrollAtCursor(deltaX, deltaY int, modifiers action.Modifiers) error {
	_, _, _ = deltaX, deltaY, modifiers
	return derrors.New(
		derrors.CodeNotSupported,
		"X11 scroll requires CGO-enabled Linux builds",
	)
}
