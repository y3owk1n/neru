//go:build linux && !cgo

package inject

import (
	"image"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/scrollanim"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

func wlrootsMoveMouseToPoint(point image.Point) error {
	_ = point
	return derrors.New(
		derrors.CodeNotSupported,
		"wlroots backend requires CGO-enabled Linux builds",
	)
}

func wlrootsClickAtPoint(
	point image.Point,
	button action.MouseButton,
	modifiers action.Modifiers,
) error {
	_, _, _ = point, button, modifiers
	return derrors.New(
		derrors.CodeNotSupported,
		"wlroots backend requires CGO-enabled Linux builds",
	)
}

func wlrootsMouseDownAtPoint(
	point image.Point,
	button action.MouseButton,
	modifiers action.Modifiers,
) error {
	_, _, _ = point, button, modifiers
	return derrors.New(
		derrors.CodeNotSupported,
		"wlroots backend requires CGO-enabled Linux builds",
	)
}

func wlrootsMouseUpAtPoint(
	point image.Point,
	button action.MouseButton,
	modifiers action.Modifiers,
) error {
	_, _, _ = point, button, modifiers
	return derrors.New(
		derrors.CodeNotSupported,
		"wlroots backend requires CGO-enabled Linux builds",
	)
}

func wlrootsMouseUp(button action.MouseButton) error {
	_ = button
	return derrors.New(
		derrors.CodeNotSupported,
		"wlroots backend requires CGO-enabled Linux builds",
	)
}

// waylandScrollBackendAvailable refuses before the animator starts, so a
// CGO_ENABLED=0 build doesn't report a scroll that moved nothing.
func waylandScrollBackendAvailable() error {
	return derrors.New(
		derrors.CodeNotSupported,
		"wlroots backend requires CGO-enabled Linux builds",
	)
}

func newWaylandScrollSession(modifiers action.Modifiers) (scrollanim.Session, error) {
	_ = modifiers

	return nil, waylandScrollBackendAvailable()
}

func wlrootsScrollAtCursor(deltaX, deltaY int, modifiers action.Modifiers) error {
	_, _, _ = deltaX, deltaY, modifiers
	return derrors.New(
		derrors.CodeNotSupported,
		"wlroots backend requires CGO-enabled Linux builds",
	)
}

func wlrootsScrollNotches(deltaX, deltaY int) error {
	_, _ = deltaX, deltaY

	return derrors.New(
		derrors.CodeNotSupported,
		"wlroots backend requires CGO-enabled Linux builds",
	)
}

// liftPhysicalModifiers is a no-op. The evdev proxy needs cgo.
func liftPhysicalModifiers() func() {
	return func() {}
}
