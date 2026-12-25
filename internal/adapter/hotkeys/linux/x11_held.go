//go:build linux

package linux

import "github.com/y3owk1n/neru/v2/internal/ports"

// x11HeldHotkeys tracks which grabbed keys are down, so a hold reports one
// press and one release. Keyed by keycode since the modifier may be up by
// KeyRelease, and a chord lookup would miss the release.
type x11HeldHotkeys map[uint32]ports.HotkeyID

// press records a grabbed key down and reports whether it's a new hold.
// Autorepeat KeyPress events return false, like the macOS tap's `down` flag.
func (h x11HeldHotkeys) press(keycode uint32, id ports.HotkeyID) bool {
	if _, down := h[keycode]; down {
		return false
	}

	h[keycode] = id

	return true
}

// release ends a hold and returns its hotkey. False for a key held before
// the grab.
func (h x11HeldHotkeys) release(keycode uint32) (ports.HotkeyID, bool) {
	id, down := h[keycode]
	if down {
		delete(h, keycode)
	}

	return id, down
}
