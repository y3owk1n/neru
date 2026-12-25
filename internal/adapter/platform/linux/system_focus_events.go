//go:build linux

package linux

import "github.com/y3owk1n/neru/v2/internal/adapter/platform/gnomeshell"

// SubscribeFocusedApp returns an fd that turns readable when the focused app
// changes. ok is false when there's none, so poll FocusedAppID. The platform
// owns the fd, so never close it.
func SubscribeFocusedApp(backend string) (int, bool) {
	switch backend {
	case backendX11:
		return x11FocusEventFD()
	case backendWaylandWlroots, backendWaylandKDE, backendWaylandCOSMIC:
		return wlrootsFocusEventFD()
	case backendWaylandGNOME:
		return gnomeshell.Shared(nil).FocusEventFD()
	default:
		return -1, false
	}
}
