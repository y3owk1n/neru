//go:build linux

package inject

import (
	eventtaplinux "github.com/y3owk1n/neru/v2/internal/adapter/eventtap/linux"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/scrollanim"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

// maxScrollUnitsPerRequest caps the notches one animated scroll travels on a
// granular backend. Continuous backends (granularity 0) aren't capped.
const maxScrollUnitsPerRequest = 50

// scrollBackendAvailable reports, without side effects, whether an animated
// scroll could ever inject here. Errors on the animation goroutine can't be
// returned, and a CGO_ENABLED=0 build reports Wayland with only stubs behind
// it (ADR 0013).
func scrollBackendAvailable() error {
	if currentLinuxBackend() == linuxBackendX11 {
		return x11ScrollBackendAvailable()
	}

	if currentLinuxBackend() == linuxBackendWayland {
		return waylandScrollBackendAvailable()
	}

	return derrors.New(
		derrors.CodeNotSupported,
		"animated scroll is not supported without an X11 or Wayland backend",
	)
}

// beginScrollSession opens a session on the live backend, read once so the
// whole animation and its modifiers use one backend.
func beginScrollSession(modifiers action.Modifiers) (scrollanim.Session, error) {
	if currentLinuxBackend() == linuxBackendX11 {
		return newX11ScrollSession(modifiers)
	}

	if currentLinuxBackend() == linuxBackendWayland {
		// Hyprland's own session is only for modified scrolls with uinput.
		// Otherwise the virtual pointer scrolls continuously.
		if modifiers != 0 &&
			hyprlandKeepsUinputScroll() &&
			eventtaplinux.IsUinputScrollAvailable() {
			return newHyprlandScrollSession(modifiers)
		}

		return newWaylandScrollSession(modifiers)
	}

	return nil, derrors.New(
		derrors.CodeNotSupported,
		"animated scroll is not supported without an X11 or Wayland backend",
	)
}

// scrollAnim runs every animated scroll on Linux.
var scrollAnim = scrollanim.New(beginScrollSession, maxScrollUnitsPerRequest)
