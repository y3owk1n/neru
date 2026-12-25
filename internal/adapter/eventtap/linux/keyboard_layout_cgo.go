//go:build linux && cgo

package linux

import "github.com/y3owk1n/neru/v2/internal/adapter/platform"

// SetKeyboardLayout forces the XKB layout keys are named in, by keymap name,
// or goes back to automatic for "". Always returns true. The backend warns if
// the keymap lacks the layout.
func (et *EventTap) SetKeyboardLayout(layoutID string) bool {
	requestedKeyboardLayout.Store(&layoutID)

	return true
}

// ListKeyboardLayouts lists the keyboard's layouts and the one keys resolve in,
// for neru doctor. On Wayland it is empty until the capture reads a keymap.
func ListKeyboardLayouts() KeyboardLayouts {
	if platform.DetectLinuxBackend().IsWayland() {
		if layouts := waylandKeyboardLayouts.Load(); layouts != nil {
			return *layouts
		}

		return KeyboardLayouts{}
	}

	return x11KeyboardLayouts()
}
