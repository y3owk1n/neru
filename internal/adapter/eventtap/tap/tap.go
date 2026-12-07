package tap

// Callback receives each captured key in Neru's key vocabulary.
type Callback func(key string)

// PassthroughCallback runs when a passthrough key goes to the focused app.
type PassthroughCallback func()

// Tap is the platform keyboard capture backend: Quartz on macOS, evdev or X11
// on Linux, a low-level hook on Windows. Unsupported methods are no-ops or
// return false, and a tap that can't set a layout still captures keys.
type Tap interface {
	// Enable starts capturing. Calling it on an enabled tap is a no-op.
	Enable()
	// Disable stops capturing without tearing the tap down.
	Disable()
	// Destroy releases the tap and its OS resources.
	Destroy()

	// SetHotkeys sets the keys the tap captures.
	SetHotkeys(hotkeys []string)
	// SetModifierPassthrough lets modifiers pass through to the focused app,
	// except for the blacklisted ones.
	SetModifierPassthrough(enabled bool, blacklist []string)
	// SetInterceptedModifierKeys sets the modifier keys the tap swallows.
	SetInterceptedModifierKeys(keys []string)
	// SetStickyModifierToggle enables the sticky-modifier behavior.
	SetStickyModifierToggle(enabled bool)
	// SetPassthroughCallback sets the callback for passthrough keys.
	SetPassthroughCallback(cb PassthroughCallback)

	// SetKeyboardLayout switches the layout used to translate keycodes, and
	// reports whether the backend could honor it.
	SetKeyboardLayout(layoutID string) bool
	// PostModifierEvent synthesizes a modifier press or release.
	PostModifierEvent(modifier string, isDown bool)
}
