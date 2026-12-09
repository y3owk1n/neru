//go:build linux

package tap

// TypedKeySource is an optional Tap extension for backends that know the
// character each key types with Shift on the reference layout. Linux names a
// key without its Shift level (Shift+;, as on macOS), so hint search and vim
// read ":" from the character. Taps without it leave them a US table.
type TypedKeySource interface {
	// SetTypedHandler sets a callback that also gets the character, "" for
	// none. It replaces the Callback while set.
	SetTypedHandler(handler func(key, text string))
}
