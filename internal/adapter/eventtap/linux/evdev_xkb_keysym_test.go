//go:build linux && cgo

package linux

import "testing"

// keysymNameDeadAcute is how both Linux taps name the dead acute key.
const keysymNameDeadAcute = "dead_acute"

// XKB keysyms from xkbcommon-keysyms.h, the same frozen numbers as X11's. Written
// as literals because a test file can't use cgo.
const (
	xkbKeysymSpace      = 0x0020 // XKB_KEY_space
	xkbKeysymBraceLeft  = 0x007B // XKB_KEY_braceleft
	xkbKeysymSemicolon  = 0x003B // XKB_KEY_semicolon
	xkbKeysymUpperM     = 0x004D // XKB_KEY_M
	xkbKeysymSterling   = 0x00A3 // XKB_KEY_sterling
	xkbKeysymADiaeresis = 0x00E4 // XKB_KEY_adiaeresis
	xkbKeysymCyrillicA  = 0x06C1 // XKB_KEY_Cyrillic_a
	xkbKeysymBackSpace  = 0xFF08 // XKB_KEY_BackSpace
	xkbKeysymTab        = 0xFF09 // XKB_KEY_Tab
	xkbKeysymReturn     = 0xFF0D // XKB_KEY_Return
	xkbKeysymPageUp     = 0xFF55 // XKB_KEY_Prior, listed before Page_Up
	xkbKeysymDelete     = 0xFFFF // XKB_KEY_Delete
	xkbKeysymKPEnter    = 0xFF8D // XKB_KEY_KP_Enter
	xkbKeysymKPHome     = 0xFF95 // XKB_KEY_KP_Home
	xkbKeysymKPPrior    = 0xFF9A // XKB_KEY_KP_Prior, listed before KP_Page_Up
	xkbKeysymKPBegin    = 0xFF9D // XKB_KEY_KP_Begin
	xkbKeysymKPMultiply = 0xFFAA // XKB_KEY_KP_Multiply
	xkbKeysymKPAdd      = 0xFFAB // XKB_KEY_KP_Add
	xkbKeysymKPSubtract = 0xFFAD // XKB_KEY_KP_Subtract
	xkbKeysymKPDivide   = 0xFFAF // XKB_KEY_KP_Divide
	xkbKeysymKP7        = 0xFFB7 // XKB_KEY_KP_7
	xkbKeysymISOLeftTab = 0xFE20 // XKB_KEY_ISO_Left_Tab
	xkbKeysymDeadAcute  = 0xFE51 // XKB_KEY_dead_acute
	xkbKeysymNoSymbol   = 0x0000 // XKB_KEY_NoSymbol
)

// TestXkbKeysymName must agree with the X11 tap (x11BaseKeyName). These are raw
// names, before keyvocab.NormalizeKey folds the chord.
func TestXkbKeysymName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		keysym uint32
		want   string
	}{
		{name: "punctuation is its character", keysym: xkbKeysymSemicolon, want: ";"},
		// The shifted level has its own keysym, whose name ("braceleft") isn't the
		// character a binding writes.
		{name: "the shifted level is its character", keysym: xkbKeysymBraceLeft, want: "{"},
		{name: "a letter keeps the case the level chose", keysym: xkbKeysymUpperM, want: "M"},
		// Latin-1 and beyond give the character, as X11 does.
		{name: "a Latin-1 symbol is its character", keysym: xkbKeysymSterling, want: "£"},
		{name: "an accented letter is its character", keysym: xkbKeysymADiaeresis, want: "ä"},
		{name: "a non-Latin letter is its character", keysym: xkbKeysymCyrillicA, want: "а"},
		// XKB calls shifted Tab ISO_Left_Tab. It's Tab.
		{name: "shifted tab is tab", keysym: xkbKeysymISOLeftTab, want: evdevKeyNameTab},
		{name: "tab", keysym: xkbKeysymTab, want: evdevKeyNameTab},
		// Space types a character but is still the named key.
		{name: "space is named, not a blank", keysym: xkbKeysymSpace, want: "space"},
		{name: "return", keysym: xkbKeysymReturn, want: evdevKeyNameReturn},
		{name: "backspace", keysym: xkbKeysymBackSpace, want: "BackSpace"},
		{name: "delete", keysym: xkbKeysymDelete, want: "Delete"},
		// xkbcommon names this keysym Prior, so the fold must key on Prior or PageUp
		// never matches a binding.
		{name: "page up", keysym: xkbKeysymPageUp, want: evdevKeyNamePageUp},
		// The keypad reports navigation keysyms with NumLock off, which fold onto the
		// main keyboard names, and characters with NumLock on.
		{name: "keypad enter is return", keysym: xkbKeysymKPEnter, want: evdevKeyNameReturn},
		{name: "keypad home folds to home", keysym: xkbKeysymKPHome, want: evdevKeyNameHome},
		{
			name:   "keypad page up folds to page up",
			keysym: xkbKeysymKPPrior,
			want:   evdevKeyNamePageUp,
		},
		{name: "keypad begin is its digit", keysym: xkbKeysymKPBegin, want: "5"},
		{name: "keypad add is its character", keysym: xkbKeysymKPAdd, want: "+"},
		{name: "keypad digit is its character", keysym: xkbKeysymKP7, want: "7"},
		// No character and no Neru name gives the keysym name, which no binding spells.
		// A blank would be dropped silently.
		{name: "a dead key keeps its name", keysym: xkbKeysymDeadAcute, want: keysymNameDeadAcute},
		{name: "no symbol is no name", keysym: xkbKeysymNoSymbol, want: ""},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if got := xkbKeysymName(testCase.keysym); got != testCase.want {
				t.Errorf("xkbKeysymName(%#x) = %q, want %q", testCase.keysym, got, testCase.want)
			}
		})
	}
}
