//go:build windows

package windows

// The hook hands a chord to the app or dispatches it to Neru, never both. It
// decides from the passthrough state the mode layer pushes down, like the macOS
// tap. A regression shows only on a Windows desktop (ADR 0011).

import (
	"testing"
	"time"
)

// The hook spells chords as pressedModifierNames builds them, lowercase.
const chordCtrlC = "ctrl+c"

// routedKey drives handleKey for one key down and reports where it went. A
// sentinel queued behind the key marks the end of what the chord dispatched.
func routedKey(t *testing.T, eventTap *EventTap, key string) ([]string, bool) {
	t.Helper()

	const sentinel = "routedKey-sentinel"

	arrived := make(chan string, 8)

	eventTap.SetHandler(func(key string) { arrived <- key })

	consumed := eventTap.handleKey(key, "", false)

	eventTap.dispatchKey(sentinel)

	var dispatched []string

	for {
		select {
		case delivered := <-arrived:
			if delivered == sentinel {
				return dispatched, consumed
			}

			dispatched = append(dispatched, delivered)
		case <-time.After(time.Second):
			t.Fatal("the dispatcher never delivered the sentinel queued behind the key")
		}
	}
}

func TestEventTap_UnboundPassthroughOff(t *testing.T) {
	t.Parallel()

	eventTap := newTestTap(t)
	eventTap.SetModifierPassthrough(false, nil)

	dispatched, consumed := routedKey(t, eventTap, chordCtrlC)

	if !consumed {
		t.Error("Ctrl+C reached the application while a mode had the keyboard")
	}

	if len(dispatched) != 1 || dispatched[0] != "ctrl+c" {
		t.Errorf("dispatched %v, want [ctrl+c]", dispatched)
	}
}

func TestEventTap_UnboundPassthroughOn(t *testing.T) {
	t.Parallel()

	eventTap := newTestTap(t)
	eventTap.SetModifierPassthrough(true, nil)

	fired := make(chan struct{}, 1)
	eventTap.SetPassthroughCallback(func() { fired <- struct{}{} })

	dispatched, consumed := routedKey(t, eventTap, chordCtrlC)

	if consumed {
		t.Error("Ctrl+C was consumed with passthrough on")
	}

	if len(dispatched) != 0 {
		t.Errorf("dispatched %v to Neru as well as passing it through", dispatched)
	}

	select {
	case <-fired:
	case <-time.After(time.Second):
		t.Error("the passthrough callback never fired, so the mode cannot refresh after the chord")
	}
}

func TestEventTap_ModeBoundChord(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(*EventTap)
	}{
		{
			name: "blacklisted, written in another modifier order",
			setup: func(eventTap *EventTap) {
				eventTap.SetModifierPassthrough(true, []string{"shift+ctrl+c"})
			},
		},
		{
			name: "intercepted by the mode",
			setup: func(eventTap *EventTap) {
				eventTap.SetModifierPassthrough(true, nil)
				eventTap.SetInterceptedModifierKeys([]string{"Ctrl+Shift+C"})
			},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			eventTap := newTestTap(t)
			testCase.setup(eventTap)

			dispatched, consumed := routedKey(t, eventTap, "ctrl+shift+c")

			if !consumed || len(dispatched) != 1 {
				t.Errorf(
					"consumed=%v dispatched=%v, want the chord consumed and dispatched once",
					consumed,
					dispatched,
				)
			}
		})
	}
}

func TestEventTap_ShiftOnlyChord(t *testing.T) {
	t.Parallel()

	eventTap := newTestTap(t)
	eventTap.SetModifierPassthrough(true, nil)

	for _, key := range []string{"Shift+A", "a", "Return"} {
		if _, consumed := routedKey(t, eventTap, key); !consumed {
			t.Errorf("%q reached the application instead of the mode", key)
		}
	}
}

func TestEventTap_RegisteredHotkey(t *testing.T) {
	t.Parallel()

	eventTap := newTestTap(t)
	eventTap.SetHotkeys([]string{"Ctrl+H"})
	eventTap.SetHotkeys([]string{"Ctrl+G", "Ctrl+Alt+;", "Primary+K"})
	eventTap.SetModifierPassthrough(false, nil)

	tests := []struct {
		key        string
		handedBack bool
	}{
		{key: "Ctrl+G", handedBack: true},
		{key: "ctrl+g", handedBack: true},
		{key: "Ctrl+g", handedBack: true},
		// Primary is the platform alias, Ctrl here.
		{key: "Primary+G", handedBack: true},
		{key: "Ctrl+K", handedBack: true},
		{key: "Ctrl+Alt+;", handedBack: true},
		// Registered before the list was replaced.
		{key: "Ctrl+H", handedBack: false},
		{key: "Ctrl+Shift+G", handedBack: false},
	}

	for _, test := range tests {
		dispatched, consumed := routedKey(t, eventTap, test.key)

		if test.handedBack && (consumed || len(dispatched) != 0) {
			t.Errorf(
				"%q: consumed=%v dispatched=%v, want the chord left to RegisterHotKey",
				test.key,
				consumed,
				dispatched,
			)
		}

		if !test.handedBack && (!consumed || len(dispatched) != 1) {
			t.Errorf(
				"%q: consumed=%v dispatched=%v, want the mode to get it, since "+
					"handing it back would leave nothing running it",
				test.key,
				consumed,
				dispatched,
			)
		}
	}
}
