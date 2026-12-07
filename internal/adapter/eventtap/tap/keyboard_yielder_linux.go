//go:build linux

package tap

// KeyboardYielder is an optional Tap extension for backends whose capture
// would catch keys Neru types into the focused window.
//
// Only X11 needs it, since XTest keys carry no origin and come back to the
// grab. The Wayland overlay fallback has the same loop but can't step aside,
// so it refuses typed keys.
type KeyboardYielder interface {
	// YieldKeyboard runs send with the capture released and recaptures after.
	// Returns KeysReachApp's error without sending if that fails.
	YieldKeyboard(send func() error) error
	// KeysReachApp reports whether a key typed now would reach the focused app.
	KeysReachApp() error
}
