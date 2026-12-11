//go:build windows

package windows

// The hook hands a chord the backend registered back to RegisterHotKey undispatched,
// so only one side runs the binding. Both sides compare the normalized form. A
// regression shows only on a Windows desktop (ADR 0011).

import "testing"

func TestEventTap_StickyNoHotkey(t *testing.T) {
	t.Parallel()

	tap := newTestTap(t)
	tap.SetHotkeys([]string{"Ctrl+Shift+J"})
	tap.notePostedModifier("shift", true)

	dispatched, consumed := routedKey(t, tap, "Ctrl+Shift+J")

	if !consumed {
		t.Fatal("Ctrl+J with sticky Shift was handed to RegisterHotKey instead of consumed")
	}

	if len(dispatched) != 1 || dispatched[0] != "Ctrl+Shift+j" {
		t.Fatalf("dispatched = %v, want the chord handed to the mode handler", dispatched)
	}

	// Pressing Shift as well makes it the user's chord again, even with the sticky
	// one still posted.
	tap.handleKey("Shift", "", false)

	if tap.handleKey("Ctrl+Shift+J", "", false) {
		t.Fatal("physical Shift+Ctrl+J under sticky Shift was not handed to RegisterHotKey")
	}

	// A held modifier autorepeats its key down, but one release ends it.
	tap.handleKey("Shift", "", false)
	tap.handleKey("Shift", "", true)

	if !tap.handleKey("Ctrl+Shift+J", "", false) {
		t.Fatal("Ctrl+J after the physical Shift release was handed to RegisterHotKey")
	}

	// Releasing the sticky modifier restores the handoff for a physical press.
	tap.notePostedModifier("shift", false)

	if tap.handleKey("Ctrl+Shift+J", "", false) {
		t.Fatal("physical Ctrl+Shift+J was consumed instead of handed to RegisterHotKey")
	}
}
