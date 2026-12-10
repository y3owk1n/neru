//go:build linux && cgo

package linux

import "testing"

// X11 keysym values for the navigation keys, from X11/keysym.h. Literals
// because `go test` rejects cgo in in-package test files.
const (
	x11KeysymHome     = 0xFF50 // XK_Home
	x11KeysymPageUp   = 0xFF55 // XK_Prior / XK_Page_Up
	x11KeysymPageDown = 0xFF56 // XK_Next / XK_Page_Down
	x11KeysymEnd      = 0xFF57 // XK_End
	x11KeysymInsert   = 0xFF63 // XK_Insert
)

// Keypad keysyms X11 reports while NumLock is off.
const (
	x11KeysymKPHome     = 0xFF95 // XK_KP_Home
	x11KeysymKPLeft     = 0xFF96 // XK_KP_Left
	x11KeysymKPUp       = 0xFF97 // XK_KP_Up
	x11KeysymKPRight    = 0xFF98 // XK_KP_Right
	x11KeysymKPDown     = 0xFF99 // XK_KP_Down
	x11KeysymKPPageUp   = 0xFF9A // XK_KP_Prior / XK_KP_Page_Up
	x11KeysymKPPageDown = 0xFF9B // XK_KP_Next / XK_KP_Page_Down
	x11KeysymKPEnd      = 0xFF9C // XK_KP_End
	x11KeysymKPEnter    = 0xFF8D // XK_KP_Enter
	x11KeysymKPBegin    = 0xFF9D // XK_KP_Begin
	x11KeysymKPInsert   = 0xFF9E // XK_KP_Insert
	x11KeysymKPDelete   = 0xFF9F // XK_KP_Delete
	x11KeysymKP0        = 0xFFB0 // XK_KP_0
	x11KeysymKP5        = 0xFFB5 // XK_KP_5
	x11KeysymKP9        = 0xFFB9 // XK_KP_9
)

func TestX11KeyFromLookupNavigation(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		got       string
		evdevCode uint16
		want      string
	}{
		{
			name:      "page up",
			got:       x11KeyFromLookup(0, nil, x11KeysymPageUp),
			evdevCode: evdevKeyPageUp,
			want:      "PageUp",
		},
		{
			name:      "page down",
			got:       x11KeyFromLookup(0, nil, x11KeysymPageDown),
			evdevCode: evdevKeyPageDown,
			want:      "PageDown",
		},
		{
			name:      "home",
			got:       x11KeyFromLookup(0, nil, x11KeysymHome),
			evdevCode: evdevKeyHome,
			want:      "Home",
		},
		{
			name:      "end",
			got:       x11KeyFromLookup(0, nil, x11KeysymEnd),
			evdevCode: evdevKeyEnd,
			want:      "End",
		},
		{
			name:      "insert",
			got:       x11KeyFromLookup(0, nil, x11KeysymInsert),
			evdevCode: evdevKeyInsert,
			want:      "Insert",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if testCase.got != testCase.want {
				t.Fatalf("x11KeyFromLookup() = %q, want %q", testCase.got, testCase.want)
			}

			if got := evdevKeyName(testCase.evdevCode); got != testCase.want {
				t.Fatalf("evdevKeyName(%d) = %q, want %q",
					testCase.evdevCode, got, testCase.want)
			}
		})
	}
}

func TestX11KeyFromLookupKeypadNav(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		got  string
		want string
	}{
		{
			name: "keypad home",
			got:  x11KeyFromLookup(0, nil, x11KeysymKPHome),
			want: xkbKeysymName(x11KeysymKPHome),
		},
		{
			name: "keypad end",
			got:  x11KeyFromLookup(0, nil, x11KeysymKPEnd),
			want: xkbKeysymName(x11KeysymKPEnd),
		},
		{
			name: "keypad page up",
			got:  x11KeyFromLookup(0, nil, x11KeysymKPPageUp),
			want: xkbKeysymName(x11KeysymKPPageUp),
		},
		{
			name: "keypad page down",
			got:  x11KeyFromLookup(0, nil, x11KeysymKPPageDown),
			want: xkbKeysymName(x11KeysymKPPageDown),
		},
		{
			name: "keypad left",
			got:  x11KeyFromLookup(0, nil, x11KeysymKPLeft),
			want: xkbKeysymName(x11KeysymKPLeft),
		},
		{
			name: "keypad right",
			got:  x11KeyFromLookup(0, nil, x11KeysymKPRight),
			want: xkbKeysymName(x11KeysymKPRight),
		},
		{
			name: "keypad up",
			got:  x11KeyFromLookup(0, nil, x11KeysymKPUp),
			want: xkbKeysymName(x11KeysymKPUp),
		},
		{
			name: "keypad down",
			got:  x11KeyFromLookup(0, nil, x11KeysymKPDown),
			want: xkbKeysymName(x11KeysymKPDown),
		},
		{
			name: "keypad insert",
			got:  x11KeyFromLookup(0, nil, x11KeysymKPInsert),
			want: xkbKeysymName(x11KeysymKPInsert),
		},
		{
			name: "keypad delete",
			got:  x11KeyFromLookup(0, nil, x11KeysymKPDelete),
			want: xkbKeysymName(x11KeysymKPDelete),
		},
		{
			name: "keypad begin",
			got:  x11KeyFromLookup(0, nil, x11KeysymKPBegin),
			want: xkbKeysymName(x11KeysymKPBegin),
		},
		{
			name: "keypad enter",
			got:  x11BaseKeyName(x11KeysymKPEnter),
			want: xkbKeysymName(x11KeysymKPEnter),
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if testCase.want == "" {
				t.Fatal("the Wayland keymap names nothing for this keysym")
			}

			if testCase.got != testCase.want {
				t.Fatalf(
					"x11KeyFromLookup() = %q, want the Wayland name %q",
					testCase.got,
					testCase.want,
				)
			}
		})
	}
}

func TestX11KeyFromLookupKeypadDigits(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		got  string
	}{
		{name: "keypad 0", got: x11KeyFromLookup(0, nil, x11KeysymKP0)},
		{name: "keypad 5", got: x11KeyFromLookup(0, nil, x11KeysymKP5)},
		{name: "keypad 9", got: x11KeyFromLookup(0, nil, x11KeysymKP9)},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if testCase.got != "" {
				t.Fatalf("x11KeyFromLookup() = %q, want %q", testCase.got, "")
			}
		})
	}
}
