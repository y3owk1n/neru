//go:build linux

package platform

import (
	"strings"
	"testing"
)

// sessionTypeWayland is the XDG_SESSION_TYPE a Wayland login writes. No
// detector reads it. Cases set it to show it alone doesn't make the backend
// Wayland.
const sessionTypeWayland = "wayland"

// TestProfileFor_LinuxStack includes Sway or Hyprland from a systemd user unit
// (SWAYSOCK but no WAYLAND_DISPLAY), which runs the X11 adapter.
func TestProfileFor_LinuxStack(t *testing.T) {
	tests := []struct {
		name           string
		sessionType    string
		currentDesktop string
		waylandDisplay string
		xDisplay       string
		wantBackend    LinuxBackend
		wantDisplay    DisplayServer
	}{
		{
			name:           "sway launched without WAYLAND_DISPLAY in its unit",
			sessionType:    sessionTypeWayland,
			currentDesktop: desktopSway,
			xDisplay:       ":0",
			wantBackend:    BackendX11,
			wantDisplay:    DisplayServerX11,
		},
		{
			name:        "plain x11 session",
			sessionType: "x11",
			xDisplay:    ":0",
			wantBackend: BackendX11,
			wantDisplay: DisplayServerX11,
		},
		{
			name:           "wlroots wayland session",
			sessionType:    sessionTypeWayland,
			currentDesktop: desktopHyprland,
			waylandDisplay: waylandDisplay,
			wantBackend:    BackendWaylandWlroots,
			wantDisplay:    DisplayServerWayland,
		},
		{
			name:           "kde wayland session",
			sessionType:    sessionTypeWayland,
			currentDesktop: desktopKDE,
			waylandDisplay: waylandDisplay,
			wantBackend:    BackendWaylandKDE,
			wantDisplay:    DisplayServerWaylandKDE,
		},
		{
			name:           "gnome wayland session",
			sessionType:    sessionTypeWayland,
			currentDesktop: "ubuntu:GNOME",
			waylandDisplay: waylandDisplay,
			wantBackend:    BackendWaylandGNOME,
			wantDisplay:    DisplayServerWaylandGNOME,
		},
		{
			name:           "cosmic wayland session",
			sessionType:    sessionTypeWayland,
			currentDesktop: desktopCOSMIC,
			waylandDisplay: waylandDisplay,
			wantBackend:    BackendWaylandCOSMIC,
			wantDisplay:    DisplayServerWaylandCOSMIC,
		},
		{
			name:           "unsupported wayland compositor",
			sessionType:    sessionTypeWayland,
			currentDesktop: "Enlightenment",
			waylandDisplay: waylandDisplay,
			wantBackend:    BackendWaylandOther,
			wantDisplay:    DisplayServerWayland,
		},
		{
			name:        "no display server at all",
			sessionType: "tty",
			wantBackend: BackendUnknown,
			wantDisplay: DisplayServerUnknown,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			resetLinuxBackendCache()
			t.Cleanup(resetLinuxBackendCache)

			t.Setenv("XDG_SESSION_TYPE", testCase.sessionType)
			t.Setenv("XDG_CURRENT_DESKTOP", testCase.currentDesktop)
			t.Setenv("WAYLAND_DISPLAY", testCase.waylandDisplay)
			t.Setenv("DISPLAY", testCase.xDisplay)

			if got := DetectLinuxBackend(); got != testCase.wantBackend {
				t.Fatalf("DetectLinuxBackend() = %v, want %v", got, testCase.wantBackend)
			}

			if got := ProfileFor(Linux).DisplayServer; got != testCase.wantDisplay {
				t.Fatalf(
					"ProfileFor(Linux).DisplayServer = %q, want %q",
					got, testCase.wantDisplay,
				)
			}
		})
	}
}

func TestLinuxKDEProfile(t *testing.T) {
	got := linuxKDEProfile()

	if got.DisplayServer != DisplayServerWaylandKDE {
		t.Fatalf("DisplayServer = %q, want %q", got.DisplayServer, DisplayServerWaylandKDE)
	}

	if got.Accessibility.Name == "" || got.Accessibility.BuildMode != "" {
		t.Fatalf("Accessibility = %+v, want user-facing Name only", got.Accessibility)
	}

	if got.Hotkeys.Name == "" {
		t.Fatal("Hotkeys.Name should describe evdev hotkey setup")
	}

	if got.KeyboardCapture.Name == "" {
		t.Fatal("KeyboardCapture.Name should describe evdev + libei setup")
	}

	if got.Overlay.Name == "" {
		t.Fatal("Overlay.Name should describe wlr-layer-shell via KWin")
	}

	// Notifications use the session bus, so KDE gets the same freedesktop
	// backend as every Linux backend (#1471). Assert against linuxProfile's
	// backend name and precondition wording so the two can't drift (#1486).
	x11Notifications := linuxProfile(DisplayServerX11).Notifications

	if !strings.Contains(got.Notifications.Name, x11Notifications.Name) {
		t.Fatalf(
			"Notifications.Name = %q, want it to name the %q backend",
			got.Notifications.Name,
			x11Notifications.Name,
		)
	}

	if !strings.Contains(x11Notifications.Notes, notificationDaemonCaveat) {
		t.Fatalf(
			"linuxProfile Notifications.Notes = %q, want it to state %q",
			x11Notifications.Notes,
			notificationDaemonCaveat,
		)
	}

	if !strings.Contains(got.Notifications.Name, notificationDaemonCaveat) {
		t.Fatalf(
			"Notifications.Name = %q, want it to state %q",
			got.Notifications.Name,
			notificationDaemonCaveat,
		)
	}
}
