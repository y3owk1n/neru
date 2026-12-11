package tap

// TypedKeySource is an optional Tap extension for backends that know the
// character each key types with Shift on the reference layout. Taps name a key
// without its Shift level (Shift+;), so hint search and vim read ":" from the
// character. A key sent without one falls back to a US table.
type TypedKeySource interface {
	// SetTypedHandler sets a callback that also gets the character, one
	// printable rune or "" for none. It replaces the Callback while set.
	SetTypedHandler(handler func(key, text string))
}
