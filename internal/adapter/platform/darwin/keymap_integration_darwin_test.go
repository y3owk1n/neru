//go:build integration && darwin

package darwin_test

import (
	"os"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/darwin"
)

// Pin the main thread during package init so TestMain still runs on it.
func init() {
	runtime.LockOSThread()
}

// TestMain services the macOS main run loop. Layout maps build on the main
// queue, which a plain `go test` binary never drains (see runloop.go).
func TestMain(m *testing.M) {
	os.Exit(darwin.RunMainLoopForTesting(m.Run))
}

// Virtual key codes under test, mirroring the KeyCode enum in keymap.h.
const (
	keyCodeReturn       = 36 // main-keyboard Return
	keyCodeDelete       = 51 // main-keyboard Delete (backspace position)
	keyCodeNumpadDot    = 65
	keyCodeNumpadClear  = 71
	keyCodeNumpadEnter  = 76
	keyCodeNumpadEquals = 81
	keyCodeNumpad0      = 82
	keyCodeNumpad5      = 87
	keyCodeNumpad9      = 92
	keyCodeNumpadDivide = 75
	keyCodeNumpadMinus  = 78
	keyCodeNumpadPlus   = 69
	keyCodeNumpadStar   = 67
)

// Named-key spellings the event tap emits on the wire.
const (
	namedKeyReturn = "Return"
	namedKeyClear  = "Clear"
)

// TestKeymap_CharacterNumpad is for #1372.
func TestKeymap_CharacterNumpad(t *testing.T) {
	tests := []struct {
		name    string
		keyCode uint16
		want    string
	}{
		{"numpad Enter folds to Return", keyCodeNumpadEnter, namedKeyReturn},
		{"numpad Clear folds to Clear", keyCodeNumpadClear, namedKeyClear},
		{"numpad digit 0 stays a digit", keyCodeNumpad0, "0"},
		{"numpad digit 5 stays a digit", keyCodeNumpad5, "5"},
		{"numpad digit 9 stays a digit", keyCodeNumpad9, "9"},
		{"numpad dot stays a dot", keyCodeNumpadDot, "."},
		{"numpad plus stays an operator", keyCodeNumpadPlus, "+"},
		{"main-keyboard Return keeps its carriage-return character", keyCodeReturn, "\r"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := darwin.KeyCodeToCharacter(testCase.keyCode, 0)
			if got != testCase.want {
				t.Errorf(
					"KeyCodeToCharacter(%d, 0) = %q, want %q",
					testCase.keyCode,
					got,
					testCase.want,
				)
			}
		})
	}
}

// TestKeymap_NameNumpad is the modifier combo half of
// #1372.
func TestKeymap_NameNumpad(t *testing.T) {
	tests := []struct {
		name    string
		keyCode uint16
		want    string
	}{
		{"numpad Enter names Return", keyCodeNumpadEnter, namedKeyReturn},
		{"numpad Clear names Clear", keyCodeNumpadClear, namedKeyClear},
		{"main-keyboard Return still names Return", keyCodeReturn, namedKeyReturn},
		{"main-keyboard Delete still names Delete", keyCodeDelete, "Delete"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := darwin.KeyCodeToName(testCase.keyCode)
			if got != testCase.want {
				t.Errorf("KeyCodeToName(%d) = %q, want %q", testCase.keyCode, got, testCase.want)
			}
		})
	}
}

func TestKeymap_NumpadNoControlChars(t *testing.T) {
	numpadKeyCodes := []uint16{
		keyCodeNumpadDot, keyCodeNumpadStar, keyCodeNumpadPlus, keyCodeNumpadClear,
		keyCodeNumpadDivide, keyCodeNumpadEnter, keyCodeNumpadMinus, keyCodeNumpadEquals,
		keyCodeNumpad0, 83, 84, 85, 86, keyCodeNumpad5, 88, 89, 91, keyCodeNumpad9,
	}

	for _, keyCode := range numpadKeyCodes {
		got := darwin.KeyCodeToCharacter(keyCode, 0)
		for _, r := range got {
			if r < 0x20 || r == 0x7f {
				t.Errorf(
					"KeyCodeToCharacter(%d, 0) = %q contains control character %U",
					keyCode, got, r,
				)
			}
		}
	}
}

// TestSetReferenceKeyboardLayout_MainBlocked
// uses an unknown layout ID. It flips the unmatched flag on any machine.
func TestSetReferenceKeyboardLayout_MainBlocked(t *testing.T) {
	const missingLayout = "com.example.keylayout.NoSuchLayout"

	_, enabledLayout, _ := darwin.KeyboardLayouts()
	if enabledLayout == "" {
		t.Fatal("KeyboardLayouts named no reference layout")
	}

	tests := []struct {
		name  string
		prior string
		next  string
	}{
		{name: "missing layout after auto", prior: "", next: missingLayout},
		{name: "auto after missing layout", prior: missingLayout, next: ""},
		{name: "enabled layout after missing layout", prior: missingLayout, next: enabledLayout},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Cleanup(func() { darwin.SetReferenceKeyboardLayout("") })

			darwin.SetReferenceKeyboardLayout(test.prior)

			if _, _, unmatched := darwin.KeyboardLayouts(); unmatched != (test.prior == missingLayout) {
				t.Fatalf("unmatched is %v after setting %q", unmatched, test.prior)
			}

			release := darwin.BlockMainQueueForTesting()
			t.Cleanup(release)

			// The call gives the main queue 500ms, so this long means it waited.
			const callLimit = 2 * time.Second

			start := time.Now()

			if !darwin.SetReferenceKeyboardLayout(test.next) {
				t.Fatal("SetReferenceKeyboardLayout reported a layout not yet applied as missing")
			}

			if elapsed := time.Since(start); elapsed >= callLimit {
				t.Fatalf("SetReferenceKeyboardLayout waited %v for the blocked main queue", elapsed)
			}

			if _, _, unmatched := darwin.KeyboardLayouts(); unmatched {
				t.Fatal("KeyboardLayouts reported a layout still queued as unmatched")
			}

			release()

			// A layout read runs on main after the queued apply, so its unmatched flag is
			// the applied outcome.
			deadline := time.Now().Add(5 * time.Second)
			for {
				names, _, unmatched := darwin.KeyboardLayouts()
				if len(names) != 0 {
					if want := test.next == missingLayout; unmatched != want {
						t.Fatalf(
							"unmatched is %v after %q applied, want %v",
							unmatched,
							test.next,
							want,
						)
					}

					return
				}

				if time.Now().After(deadline) {
					t.Fatal("KeyboardLayouts read nothing after the main queue was released")
				}

				time.Sleep(50 * time.Millisecond)
			}
		})
	}
}

// TestKeyboardLayouts_MainBlocked
// relies on TIS being the only source of names. An empty list means TIS never ran.
func TestKeyboardLayouts_MainBlocked(t *testing.T) {
	_, _, wantUnmatched := darwin.KeyboardLayouts()

	release := darwin.BlockMainQueueForTesting()
	t.Cleanup(release)

	type layouts struct {
		names     []string
		reference string
		unmatched bool
	}

	result := make(chan layouts, 1)

	go func() {
		names, reference, unmatched := darwin.KeyboardLayouts()
		result <- layouts{names: names, reference: reference, unmatched: unmatched}
	}()

	var blocked layouts

	select {
	case blocked = <-result:
	case <-time.After(2 * time.Second):
		t.Fatal("KeyboardLayouts waited for the blocked main queue")
	}

	if len(blocked.names) != 0 || blocked.reference != "" {
		t.Fatalf(
			"KeyboardLayouts read %v and %q off the main thread",
			blocked.names,
			blocked.reference,
		)
	}

	if blocked.unmatched != wantUnmatched {
		t.Fatalf(
			"unmatched is %v while the main queue is blocked, want %v",
			blocked.unmatched,
			wantUnmatched,
		)
	}

	release()

	names, reference, _ := darwin.KeyboardLayouts()
	if len(names) == 0 {
		t.Fatal("KeyboardLayouts read nothing after the main queue was released")
	}

	if !slices.Contains(names, reference) {
		t.Fatalf("reference layout %q is not among the enabled layouts %v", reference, names)
	}
}
