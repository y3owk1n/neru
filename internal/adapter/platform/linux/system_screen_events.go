//go:build linux

package linux

// SubscribeScreenChange returns an fd that turns readable when the display
// layout changes (RandR on X11, wl_output add and remove on Wayland). ok is
// false when there's none. The platform owns the fd, so never close it.
func SubscribeScreenChange(backend string) (int, bool) {
	switch backend {
	case backendX11:
		return x11ScreenEventFD()
	case backendWaylandWlroots, backendWaylandKDE, backendWaylandCOSMIC, backendWaylandGNOME:
		return wlrootsScreenEventFD()
	default:
		return -1, false
	}
}

// RefreshScreens reloads the wlroots screen cache after a screen change. No-op
// on X11, which enumerates live.
func RefreshScreens(backend string) {
	switch backend {
	case backendWaylandWlroots, backendWaylandKDE, backendWaylandCOSMIC, backendWaylandGNOME:
		wlrootsRefreshScreens()
	}
}
