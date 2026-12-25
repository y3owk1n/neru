//go:build linux && cgo

package linux

import (
	"os"
	"strings"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay"
	overlaymanager "github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
)

func (et *EventTap) runWayland() {
	defer close(et.doneCh)

	if os.Getenv("WAYLAND_DISPLAY") == "" {
		return
	}

	if et.runWaylandEvdev() {
		return
	}

	mgr := overlay.Get()
	if mgr == nil {
		return
	}

	keyCh := mgr.WaylandKeyboardChannel()
	if keyCh == nil {
		return
	}

	// No usable evdev, so ask the compositor for keyboard focus. Only Linux
	// overlays support it, hence the optional interface.
	if capture, ok := mgr.(overlaymanager.KeyboardCaptureController); ok {
		capture.SetKeyboardCaptureEnabled(true)
		defer capture.SetKeyboardCaptureEnabled(false)

		et.overlayCapture.Store(true)
		defer et.overlayCapture.Store(false)
	}

	for {
		select {
		case <-et.stopCh:
			return
		case typed, ok := <-keyCh:
			if !ok {
				return
			}

			key := keyvocab.NormalizeKey(typed.Name)
			if key == "" {
				continue
			}

			if strings.HasPrefix(key, "__modifier_") && !et.stickyToggleEnabled() {
				continue
			}
			// No consumeSyntheticModifierEvent here. Virtual keyboard modifiers
			// send no wl_keyboard.key events, so they never reach keyCh.

			et.dispatchTypedKey(key, typed.Text)
		}
	}
}
