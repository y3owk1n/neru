package hotkeys

import "github.com/y3owk1n/neru/v2/internal/ports"

// HotkeyID and Callback alias the port types.
type (
	// HotkeyID identifies one registered hotkey.
	HotkeyID = ports.HotkeyID
	// Callback is invoked when a registered hotkey fires.
	Callback = ports.HotkeyCallback
)
