//go:build linux

package linux

import "github.com/y3owk1n/neru/v2/internal/adapter/platform/gnomeshell"

// FocusedAppID returns the focused app's per-app config key for backend (a
// platform.LinuxBackend.String() value). WM_CLASS on X11 and GNOME (from the
// extension), the foreign-toplevel app_id on wlroots, KDE and COSMIC. ok is
// false on unknown backends, with nothing focused, or without the source.
func FocusedAppID(backend string) (string, bool) {
	switch backend {
	case backendX11:
		return x11FocusedAppID()
	case backendWaylandWlroots, backendWaylandKDE, backendWaylandCOSMIC:
		return WaylandFocusedAppID()
	case backendWaylandGNOME:
		appID, _, ok := gnomeFocusedAppIdentity()

		return appID, ok
	default:
		return "", false
	}
}

// FocusedAppIdentity returns the focused window's app_id and title from one
// snapshot. false when there is no live source.
func FocusedAppIdentity(backend string) (string, string, bool) {
	switch backend {
	case backendX11:
		return x11FocusedAppIdentity()
	case backendWaylandGNOME:
		return gnomeFocusedAppIdentity()
	default:
		return WaylandFocusedAppIdentity()
	}
}

// gnomeFocusedAppIdentity reads the extension's cache. EnsureStarted runs
// every read since the shell can reload the extension.
func gnomeFocusedAppIdentity() (string, string, bool) {
	bridge := gnomeshell.Shared(nil)
	bridge.EnsureStarted()

	window, found, err := bridge.Focused()
	if err != nil || !found {
		return "", "", false
	}

	return window.AppID, window.Title, true
}
