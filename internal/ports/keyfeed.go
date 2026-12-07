package ports

import "context"

// KeyFeedPort injects synthetic keystrokes into the focused app. It backs
// `neru key <key>...`.
//
// Implementations report derrors.CodeNotSupported when there is no injection
// path, and the key_feed capability entry must agree.
type KeyFeedPort interface {
	// Feed posts a single key or chord to the focused application.
	//
	// key is in keyvocab.CanonicalHotkeyForPlatform form: "a", "B", "Return",
	// "F1", "Ctrl+c", "Ctrl+Shift+Space". A lone uppercase letter gets Shift.
	//
	// Returns CodeInvalidInput for an unparseable or empty key, and
	// CodeNotSupported on platforms with no injection path.
	Feed(ctx context.Context, key string) error
}

// KeyFeedGate is an optional KeyFeedPort extension for when fed keys can't
// reach the app for a while, as on Linux Wayland while Neru holds the keyboard
// through its overlay.
type KeyFeedGate interface {
	// ReachesApp returns nil if a key fed now would reach the focused app, and
	// otherwise says why not. Types nothing.
	ReachesApp() error
}
