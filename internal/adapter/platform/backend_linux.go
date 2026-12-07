//go:build linux

package platform

import (
	"os"
	"strings"
	"sync"
)

// LinuxBackend identifies the Linux runtime backend family Neru should target.
type LinuxBackend int

const (
	// BackendUnknown means no supported display backend could be detected.
	BackendUnknown LinuxBackend = iota
	// BackendX11 targets the classic X11 desktop stack.
	BackendX11
	// BackendWaylandWlroots targets wlroots-based compositors on Wayland.
	BackendWaylandWlroots
	// BackendWaylandGNOME targets GNOME Shell (Mutter) on Wayland. Mutter has
	// no wlr protocols past xdg-output, so the overlay is an override-redirect
	// Xwayland window and pointer and capture go through libei and the portal.
	// Served only while Xwayland is reachable (XwaylandAvailable).
	BackendWaylandGNOME
	// BackendWaylandKDE targets KDE Plasma Wayland. KWin has the same layer
	// shell and virtual pointer protocols Neru uses on wlroots.
	BackendWaylandKDE
	// BackendWaylandCOSMIC targets System76 COSMIC (cosmic-comp). It has layer
	// shell and the virtual keyboard but no virtual pointer or screencopy, so
	// pointer and capture go through libei and the portal.
	BackendWaylandCOSMIC
	// BackendWaylandOther means a non-wlroots Wayland compositor was detected.
	BackendWaylandOther
)

const unknownBackendString = "unknown"

// String returns a stable backend label for logs and capability details.
func (b LinuxBackend) String() string {
	switch b {
	case BackendX11:
		return "x11"
	case BackendWaylandWlroots:
		return "wayland-wlroots"
	case BackendWaylandGNOME:
		return "wayland-gnome"
	case BackendWaylandKDE:
		return "wayland-kde"
	case BackendWaylandCOSMIC:
		return "wayland-cosmic"
	case BackendWaylandOther:
		return "wayland-other"
	case BackendUnknown:
		return unknownBackendString
	default:
		return unknownBackendString
	}
}

// IsWayland reports whether this backend runs under a Wayland compositor.
func (b LinuxBackend) IsWayland() bool {
	switch b {
	case BackendWaylandWlroots,
		BackendWaylandKDE,
		BackendWaylandCOSMIC,
		BackendWaylandGNOME,
		BackendWaylandOther:
		return true
	case BackendX11, BackendUnknown:
		return false
	default:
		return false
	}
}

// displayServer returns the label `neru info` and `neru doctor` report.
// Derived from the backend, never re-read from the environment (#1429).
func (b LinuxBackend) displayServer() DisplayServer {
	switch b {
	case BackendX11:
		return DisplayServerX11
	case BackendWaylandKDE:
		return DisplayServerWaylandKDE
	case BackendWaylandCOSMIC:
		return DisplayServerWaylandCOSMIC
	case BackendWaylandGNOME:
		return DisplayServerWaylandGNOME
	case BackendWaylandWlroots, BackendWaylandOther:
		return DisplayServerWayland
	case BackendUnknown:
		return DisplayServerUnknown
	default:
		return DisplayServerUnknown
	}
}

var (
	cachedBackend      LinuxBackend
	cachedBackendOnce  sync.Once
	cachedHyprland     bool
	cachedHyprlandOnce sync.Once
	cachedXwayland     bool
	cachedXwaylandOnce sync.Once
)

// resetLinuxBackendCache clears the cached detection. Tests only.
func resetLinuxBackendCache() {
	cachedBackendOnce = sync.Once{}
	cachedBackend = BackendUnknown
	cachedHyprlandOnce = sync.Once{}
	cachedHyprland = false
	cachedXwaylandOnce = sync.Once{}
	cachedXwayland = false
}

// detectLinuxBackend picks the backend family from the environment. Cached,
// since the environment doesn't change and this runs on hot paths.
func detectLinuxBackend() LinuxBackend {
	cachedBackendOnce.Do(func() {
		cachedBackend = detectLinuxBackendFromEnv(
			os.Getenv("XDG_CURRENT_DESKTOP"),
			os.Getenv("WAYLAND_DISPLAY"),
			os.Getenv("DISPLAY"),
		)
	})

	return cachedBackend
}

// DetectLinuxBackend returns the detected Linux backend family.
func DetectLinuxBackend() LinuxBackend {
	return detectLinuxBackend()
}

// IsHyprlandSession reports whether this wlroots session is Hyprland.
// LinuxBackend leaves it out because subsystems dispatch on the protocol
// family (internal/adapter/platform/AGENTS.md).
//
// Reads XDG_CURRENT_DESKTOP. HYPRLAND_INSTANCE_SIGNATURE only says a Hyprland
// socket is reachable (internal/architecture/compositor_socket_test.go). A
// Hyprland session with no XDG_CURRENT_DESKTOP reads as plain wlroots.
func IsHyprlandSession() bool {
	cachedHyprlandOnce.Do(func() {
		cachedHyprland = isHyprlandFromEnv(
			os.Getenv("XDG_CURRENT_DESKTOP"),
			os.Getenv("WAYLAND_DISPLAY"),
		)
	})

	return cachedHyprland
}

// XwaylandAvailable reports whether a Wayland session also exposes Xwayland,
// which the GNOME backend draws on (docs/guide/linux-desktops.md). DISPLAY is
// read only in this file (#1429, internal/architecture/compositor_detector_test.go).
func XwaylandAvailable() bool {
	cachedXwaylandOnce.Do(func() {
		cachedXwayland = os.Getenv("DISPLAY") != ""
	})

	return cachedXwayland
}

// isHyprlandFromEnv needs the detector to say wlroots first. A desktop naming
// Hyprland on any other backend is a stale variable.
func isHyprlandFromEnv(currentDesktop string, waylandDisplay string) bool {
	if detectLinuxBackendFromEnv(currentDesktop, waylandDisplay, "") != BackendWaylandWlroots {
		return false
	}

	return strings.Contains(strings.ToUpper(currentDesktop), "HYPRLAND")
}

func detectLinuxBackendFromEnv(
	currentDesktop string,
	waylandDisplay string,
	xDisplay string,
) LinuxBackend {
	if waylandDisplay != "" {
		desktop := strings.ToUpper(currentDesktop)

		switch {
		case strings.Contains(desktop, "GNOME"):
			return BackendWaylandGNOME
		case strings.Contains(desktop, "KDE"):
			return BackendWaylandKDE
		case strings.Contains(desktop, "COSMIC"):
			return BackendWaylandCOSMIC
		case desktop == "":
			return BackendWaylandWlroots
		case strings.Contains(desktop, "SWAY"),
			strings.Contains(desktop, "HYPRLAND"),
			strings.Contains(desktop, "NIRI"),
			strings.Contains(desktop, "RIVER"),
			strings.Contains(desktop, "WAYFIRE"),
			strings.Contains(desktop, "LABWC"),
			// Compositors tag themselves "<name>:wlroots" for
			// xdg-desktop-portal-wlr (labwc sets "labwc:wlroots").
			strings.Contains(desktop, "WLROOTS"):
			return BackendWaylandWlroots
		default:
			return BackendWaylandOther
		}
	}

	if xDisplay != "" {
		return BackendX11
	}

	return BackendUnknown
}
