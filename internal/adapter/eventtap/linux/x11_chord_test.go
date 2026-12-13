//go:build linux && cgo

package linux

// The X11 tap must spell chords like the evdev tap. The base key comes from the
// keysym, since with Ctrl held the server's string disagrees with it. Keysyms are
// literals because a test file can't use cgo.

import "testing"

// X11 keysyms from X11/keysym.h, frozen protocol numbers.
const (
	x11KeysymSpace      = 0x020      // XK_space
	x11KeysymSemicolon  = 0x03b      // XK_semicolon
	x11KeysymColon      = 0x03a      // XK_colon
	x11KeysymUpperG     = 0x047      // XK_G
	x11KeysymLowerC     = 0x063      // XK_c
	x11KeysymLowerG     = 0x067      // XK_g
	x11KeysymReturnKey  = 0xFF0D     // XK_Return
	x11KeysymCyrillicA  = 0x6C1      // XK_Cyrillic_a, outside Latin-1
	x11KeysymDeadAcute  = 0xFE51     // XK_dead_acute
	x11KeysymAudioMute  = 0x1008FF12 // XF86XK_AudioMute
	x11KeysymISOLeftTab = 0xFE20     // XK_ISO_Left_Tab, what Shift+Tab resolves to
	x11KeysymKPMultiply = 0xFFAA     // XK_KP_Multiply
	x11KeysymKPDecimal  = 0xFFAE     // XK_KP_Decimal
	x11KeysymKPEqual    = 0xFFBD     // XK_KP_Equal
	x11KeysymDelete     = 0xFFFF     // XK_Delete, which types \x7f
)

func TestX11BaseKeyName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		keysym uint32
		want   string
	}{
		{name: "a letter is its character", keysym: x11KeysymLowerG, want: "g"},
		{name: "the shifted level is its own character", keysym: x11KeysymUpperG, want: "G"},
		{name: "punctuation is its character", keysym: x11KeysymSemicolon, want: ";"},
		{name: "so is the shifted punctuation", keysym: x11KeysymColon, want: ":"},
		// XK_space is 0x20, inside the printable range, but must still be named.
		{name: "a named key wins over its character", keysym: x11KeysymSpace, want: "Space"},
		{name: "a named key with no character", keysym: x11KeysymReturnKey, want: "Return"},
		{name: "a keysym outside Latin-1 is its character", keysym: x11KeysymCyrillicA, want: "а"},
		{
			name:   "a dead key is its keysym name",
			keysym: x11KeysymDeadAcute,
			want:   keysymNameDeadAcute,
		},
		// NumLock on keypad keysyms are outside Latin-1 too. Wayland names them
		// by their character.
		{name: "a keypad digit is its character", keysym: x11KeysymKP0, want: "0"},
		{name: "keypad decimal is its character", keysym: x11KeysymKPDecimal, want: "."},
		{name: "a keypad operator is its character", keysym: x11KeysymKPMultiply, want: "*"},
		{name: "keypad equal is its character", keysym: x11KeysymKPEqual, want: "="},
		{name: "forward delete is named", keysym: x11KeysymDelete, want: "Delete"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if got := x11BaseKeyName(testCase.keysym); got != testCase.want {
				t.Errorf("x11BaseKeyName(%#x) = %q, want %q", testCase.keysym, got, testCase.want)
			}
		})
	}
}

func TestX11ChordName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		mods   linuxModifierState
		keysym uint32
		want   string
	}{
		{
			name:   "nothing held is the bare key",
			keysym: x11KeysymLowerG,
			want:   "g",
		},
		{
			// The string is no use here. XLookupString gives \x03.
			name:   "ctrl names the key, not the control character",
			mods:   linuxModifierState{ctrl: 1},
			keysym: x11KeysymLowerC,
			want:   "Ctrl+c",
		},
		{
			name:   "ctrl names a keypad digit",
			mods:   linuxModifierState{ctrl: 1},
			keysym: x11KeysymKP0,
			want:   "Ctrl+0",
		},
		{
			// Shift goes in the prefix and NormalizeKey folds the case, so this is
			// "Shift+g", the same as the evdev reader. A config "Shift+L" matches that form.
			name:   "shift is carried in the prefix, with the case folded",
			mods:   linuxModifierState{shift: 1},
			keysym: x11KeysymUpperG,
			want:   "Shift+g",
		},
		{
			// Super is cmd in Neru's vocabulary.
			name:   "super reaches the handler as a cmd chord",
			mods:   linuxModifierState{cmd: 1},
			keysym: x11KeysymSemicolon,
			want:   "Cmd+;",
		},
		{
			name:   "the modifiers keep their canonical order",
			mods:   linuxModifierState{shift: 1, ctrl: 1, alt: 1, cmd: 1},
			keysym: x11KeysymLowerG,
			want:   "Shift+Ctrl+Alt+Cmd+g",
		},
		{
			// The server resolves Shift+Tab to ISO_Left_Tab. The chord must be what a config
			// file writes.
			name:   "shifted tab is Shift+Tab",
			mods:   linuxModifierState{shift: 1},
			keysym: x11KeysymISOLeftTab,
			want:   "Shift+Tab",
		},
		{
			// Unnamed with no string, so nothing to dispatch.
			name:   "an unnamed keysym with no character is dropped",
			mods:   linuxModifierState{ctrl: 1},
			keysym: x11KeysymAudioMute,
			want:   "",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mods := testCase.mods

			got := x11ChordName(&mods, x11BaseKeyName(testCase.keysym))
			if got != testCase.want {
				t.Errorf(
					"chord for %#x = %q, want %q",
					testCase.keysym,
					got,
					testCase.want,
				)
			}
		})
	}
}

func TestX11KeysymText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		keysym uint32
		want   string
	}{
		{name: "the shifted punctuation", keysym: x11KeysymColon, want: ":"},
		{name: "a Unicode keysym", keysym: x11KeysymCyrillicA, want: "а"},
		{name: "space types no character a binding reads", keysym: x11KeysymSpace, want: ""},
		{name: "a named key types nothing", keysym: x11KeysymReturnKey, want: ""},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if got := x11KeysymText(testCase.keysym); got != testCase.want {
				t.Errorf("x11KeysymText(%#x) = %q, want %q", testCase.keysym, got, testCase.want)
			}
		})
	}
}

func TestLinuxModifierState_Held(t *testing.T) {
	t.Parallel()

	type step struct {
		isDown bool
		want   bool
	}

	tests := []struct {
		name  string
		steps []step
	}{
		{"tap", []step{{true, true}, {false, false}}},
		{"both sides overlap", []step{{true, true}, {true, true}, {false, true}, {false, false}}},
		{"release with no press, then a tap", []step{{false, false}, {true, true}, {false, false}}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var state linuxModifierState

			for index, step := range test.steps {
				state.update(evdevModifierShift, step.isDown)

				if got := state.held(evdevModifierShift); got != step.want {
					t.Fatalf("step %d: held = %v, want %v", index, got, step.want)
				}
			}
		})
	}
}

func TestLinuxModifierState_CapAt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		physical linuxModifierState
		queried  linuxModifierState
		want     linuxModifierState
	}{
		{
			"released during a yield",
			linuxModifierState{ctrl: 1},
			linuxModifierState{},
			linuxModifierState{},
		},
		{
			"held by Neru, not the user",
			linuxModifierState{},
			linuxModifierState{ctrl: 1},
			linuxModifierState{},
		},
		{
			"one of two released",
			linuxModifierState{shift: 2},
			linuxModifierState{shift: 1},
			linuxModifierState{shift: 1},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := test.physical
			got.capAt(test.queried)

			if got != test.want {
				t.Errorf("capAt = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestLinuxModifierState_Minus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		state linuxModifierState
		other linuxModifierState
		want  linuxModifierState
	}{
		{
			"sticky hold under a user hold",
			linuxModifierState{ctrl: 2},
			linuxModifierState{ctrl: 1},
			linuxModifierState{ctrl: 1},
		},
		{
			"never below zero",
			linuxModifierState{},
			linuxModifierState{shift: 1},
			linuxModifierState{},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := test.state.minus(test.other)
			if got != test.want {
				t.Errorf("minus = %+v, want %+v", got, test.want)
			}
		})
	}
}
