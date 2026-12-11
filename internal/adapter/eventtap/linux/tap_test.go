//go:build linux

package linux

import (
	"sync"
	"testing"
	"time"

	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/action"
)

const (
	chordCtrlC     = "Ctrl+c"
	chordShiftCtrl = "shift+ctrl+t"
)

// TestEventTap_SyntheticTapConsumable is #1484.
func TestEventTap_SyntheticTapConsumable(t *testing.T) {
	t.Parallel()

	eventTap := NewEventTap(nil, nil)

	eventTap.RememberSyntheticModifier(action.ModCtrl, true)
	eventTap.RememberSyntheticModifier(action.ModCtrl, false)

	if !eventTap.consumeSyntheticModifierEvent(evdevModifierCtrl, true) {
		t.Fatal("the injected ctrl press was not consumed, so the tap counts it as the user's")
	}

	if !eventTap.consumeSyntheticModifierEvent(evdevModifierCtrl, false) {
		t.Fatal("the injected ctrl release was not consumed, completing a false modifier tap")
	}
}

func TestEventTap_UninjectedModifier(t *testing.T) {
	t.Parallel()

	eventTap := NewEventTap(nil, nil)

	eventTap.RememberSyntheticModifier(action.ModCtrl, true)

	if eventTap.consumeSyntheticModifierEvent(evdevModifierShift, true) {
		t.Fatal("a shift press nothing injected was consumed")
	}

	if eventTap.consumeSyntheticModifierEvent(evdevModifierCtrl, false) {
		t.Fatal("a ctrl release nothing injected was consumed")
	}
}

// TestEventTap_SyntheticOnePerEvent requires the mapping from injection names
// to tap names to be one to one. The grab reads each key event under one name
// and consumes one queue entry. An extra entry would sit out the suppression
// window and swallow a real modifier press.
func TestEventTap_SyntheticOnePerEvent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		modifiers action.Modifiers
		want      []string
	}{
		{
			name:      "cmd",
			modifiers: action.ModCmd,
			want:      []string{evdevModifierCmd},
		},
		{
			name:      "shift",
			modifiers: action.ModShift,
			want:      []string{evdevModifierShift},
		},
		{
			name:      "alt",
			modifiers: action.ModAlt,
			want:      []string{evdevModifierAlt},
		},
		{
			name:      "ctrl",
			modifiers: action.ModCtrl,
			want:      []string{evdevModifierCtrl},
		},
		{
			// An X11 layout with Meta on the Super key puts one keycode under two
			// modifier names. Registering both would leave an entry behind.
			name:      "a set naming two modifiers",
			modifiers: action.ModAlt | action.ModCmd,
			want:      nil,
		},
		{name: "nothing to announce", modifiers: 0, want: nil},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			eventTap := NewEventTap(nil, nil)
			eventTap.RememberSyntheticModifier(testCase.modifiers, true)

			for _, modifier := range testCase.want {
				if !eventTap.consumeSyntheticModifierEvent(modifier, true) {
					t.Fatalf("RememberSyntheticModifier(%s) did not register %q",
						testCase.modifiers, modifier)
				}
			}

			everyModifier := []string{
				evdevModifierCmd,
				evdevModifierShift,
				evdevModifierAlt,
				evdevModifierCtrl,
			}
			for _, modifier := range everyModifier {
				if eventTap.consumeSyntheticModifierEvent(modifier, true) {
					t.Fatalf("RememberSyntheticModifier(%s) registered a stray %q",
						testCase.modifiers, modifier)
				}
			}
		})
	}
}

func TestShouldPassthroughChord(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		enabled     bool
		blacklist   []string
		intercepted []string
		chord       string
		text        string
		want        bool
	}{
		{name: "disabled", enabled: false, chord: chordCtrlC, want: false},
		{
			// The enabled flag is checked before the blacklist.
			name:      "disabled with a blacklist",
			enabled:   false,
			blacklist: []string{"Ctrl+x"},
			chord:     "Ctrl+y",
			want:      false,
		},
		{name: "unbound ctrl passes", enabled: true, chord: chordCtrlC, want: true},
		{name: "unbound alt passes", enabled: true, chord: "Alt+Left", want: true},
		{name: "shift only excluded", enabled: true, chord: "Shift+a", want: false},
		{name: "plain key excluded", enabled: true, chord: "c", want: false},
		{
			name:      "blacklisted consumed",
			enabled:   true,
			blacklist: []string{chordCtrlC},
			chord:     chordCtrlC,
			want:      false,
		},
		{
			name:      "blacklist order independent",
			enabled:   true,
			blacklist: []string{"Cmd+Shift+K"},
			chord:     "Shift+Cmd+k",
			want:      false,
		},
		{
			name:        "intercepted consumed",
			enabled:     true,
			intercepted: []string{"Ctrl+j"},
			chord:       "Ctrl+j",
			want:        false,
		},
		{
			name:        "intercepted under the old shifted spelling",
			enabled:     true,
			intercepted: []string{"Ctrl+Shift+:"},
			chord:       "Ctrl+Shift+;",
			text:        ":",
			want:        false,
		},
		{
			name:      "non-blacklisted sibling passes",
			enabled:   true,
			blacklist: []string{chordCtrlC},
			chord:     "Ctrl+v",
			want:      true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			eventTap := NewEventTap(nil, nil)
			eventTap.SetModifierPassthrough(testCase.enabled, testCase.blacklist)
			eventTap.SetInterceptedModifierKeys(testCase.intercepted)

			if got := eventTap.shouldPassthroughChord(
				testCase.chord,
				testCase.text,
			); got != testCase.want {
				t.Fatalf(
					"shouldPassthroughChord(%q) = %t, want %t",
					testCase.chord,
					got,
					testCase.want,
				)
			}
		})
	}
}

// TestEventTap_DestroyInFlightKey is the Linux side of
// eventtap.Adapter.Destroy's lock rule. Destroy waits for the dispatch
// goroutine, which delivers into the mode handler under its lock. So neither
// the adapter nor the tap may hold its lock across that wait. The callback
// here takes et.mu while Destroy waits.
func TestEventTap_DestroyInFlightKey(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name  string
		typed bool
	}{{name: "plain"}, {name: "typed", typed: true}} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var eventTap *EventTap

			callbackEntered := make(chan struct{})
			releaseCallback := make(chan struct{})

			deliver := func() {
				close(callbackEntered)
				<-releaseCallback

				// Blocks forever if Destroy holds et.mu across its wait.
				eventTap.SetHotkeys(nil)
			}

			eventTap = NewEventTap(func(string) { deliver() }, nil)
			if test.typed {
				eventTap.SetTypedHandler(func(_, _ string) { deliver() })
			}

			eventTap.dispatchTypedKey("u", "u")
			<-callbackEntered

			destroyReturned := make(chan struct{})

			go func() {
				defer close(destroyReturned)

				eventTap.Destroy()
			}()

			select {
			case <-destroyReturned:
				t.Fatal("Destroy returned while a key was still being delivered")
			case <-time.After(50 * time.Millisecond):
			}

			close(releaseCallback)

			select {
			case <-destroyReturned:
			case <-time.After(2 * time.Second):
				t.Fatal("Destroy never returned: the dispatcher is parked on a lock Destroy holds")
			}
		})
	}
}

func TestEventTap_YieldOverlayHeld(t *testing.T) {
	eventTap := NewEventTap(func(string) {}, nil)
	defer eventTap.Destroy()

	err := eventTap.KeysReachApp()
	if err != nil {
		t.Fatalf("KeysReachApp with nothing captured = %v, want nil", err)
	}

	eventTap.overlayCapture.Store(true)

	err = eventTap.KeysReachApp()
	if !derrors.IsNotSupported(err) {
		t.Fatalf("KeysReachApp under the overlay's capture = %v, want CodeNotSupported", err)
	}

	sent := false

	err = eventTap.YieldKeyboard(func() error {
		sent = true

		return nil
	})
	if !derrors.IsNotSupported(err) || sent {
		t.Fatalf(
			"YieldKeyboard under the overlay's capture = %v and sent = %v, want CodeNotSupported unsent",
			err,
			sent,
		)
	}
}

// TestEventTap_PassthroughInOrder checks the passthrough callback runs between
// the keys around it, as on Windows and macOS, even while the handler is busy.
func TestEventTap_PassthroughInOrder(t *testing.T) {
	t.Parallel()

	order := make(chan string, 3)
	firstEntered := make(chan struct{})
	releaseFirst := make(chan struct{})

	eventTap := NewEventTap(func(key string) {
		if key == "a" {
			close(firstEntered)
			<-releaseFirst
		}

		order <- key
	}, nil)
	defer eventTap.Destroy()

	// Runs before Destroy, which waits for the handler held on "a".
	release := sync.OnceFunc(func() { close(releaseFirst) })
	defer release()

	eventTap.SetPassthroughCallback(func() { order <- "passthrough" })

	eventTap.dispatchKey("a")

	select {
	case <-firstEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("the first key was not handled")
	}

	eventTap.firePassthroughCallback()
	eventTap.dispatchKey("b")
	release()

	for _, want := range []string{"a", "passthrough", "b"} {
		select {
		case got := <-order:
			if got != want {
				t.Fatalf("handled %q, want %q next", got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("nothing handled, want %q next", want)
		}
	}
}
