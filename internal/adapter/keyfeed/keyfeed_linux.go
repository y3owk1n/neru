//go:build linux

package keyfeed

import (
	"github.com/y3owk1n/neru/v2/internal/adapter/platform"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/linux"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/linux/inject"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// postKey posts a normalized key. X11 uses XTest (inject.FeedKeyX11). Wayland
// uses uinput when /dev/uinput is writable (wlroots and KWin), else
// zwp_virtual_keyboard_v1, which only wlroots compositors (niri, Sway,
// Hyprland, River) expose.
func postKey(normalized string) error {
	if !platform.DetectLinuxBackend().IsWayland() {
		return inject.FeedKeyX11(normalized)
	}

	return inject.YieldKeyboard(func() error { return linux.FeedKey(normalized) })
}

// ReachesApp implements ports.KeyFeedGate. A key fed while the Wayland
// fallback holds the keyboard through the overlay comes back to Neru.
func (a *Adapter) ReachesApp() error {
	return inject.KeysReachApp()
}

var _ ports.KeyFeedGate = (*Adapter)(nil)
