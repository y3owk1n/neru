//go:build integration && darwin

package darwin_test

import (
	"slices"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/darwin"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
)

// carbonKeyCodes maps each named key macOS can reach to its Carbon virtual key
// code (kVK_* in HIToolbox/Events.h, a frozen ABI). Keys are the spellings the
// event tap emits.
var carbonKeyCodes = map[string]uint16{
	keyvocab.KeySpace:    49,
	keyvocab.KeyReturn:   36,
	keyvocab.KeyEscape:   53,
	keyvocab.KeyTab:      48,
	keyvocab.KeyDelete:   51,
	keyvocab.KeyLeft:     123,
	keyvocab.KeyRight:    124,
	keyvocab.KeyDown:     125,
	keyvocab.KeyUp:       126,
	keyvocab.KeyPageUp:   116,
	keyvocab.KeyPageDown: 121,
	keyvocab.KeyHome:     115,
	keyvocab.KeyEnd:      119,
	"F1":                 122,
	"F2":                 120,
	"F3":                 99,
	"F4":                 118,
	"F5":                 96,
	"F6":                 97,
	"F7":                 98,
	"F8":                 100,
	"F9":                 101,
	"F10":                109,
	"F11":                103,
	"F12":                111,
	"F13":                105,
	"F14":                107,
	"F15":                113,
	"F16":                106,
	"F17":                64,
	"F18":                79,
	"F19":                80,
	"F20":                90,
}

// sharedNameKeyCodes are key codes that read as another key's name. Forward
// delete reads as Delete, as on Linux and Windows.
var sharedNameKeyCodes = map[uint16]string{117: keyvocab.KeyDelete}

// darwinNamedKeyGaps are named keys with no Carbon key code. Bindings on them
// fire only on Linux and Windows.
var darwinNamedKeyGaps = []string{"F21", "F22", "F23", "F24", keyvocab.KeyInsert}

func TestParseKeyString_NamedKeys(t *testing.T) {
	for _, name := range keyvocab.NamedKeys() {
		keyCode, _, parsed := darwin.ParseKeyString(name)

		if slices.Contains(darwinNamedKeyGaps, name) {
			if parsed {
				t.Errorf(
					"ParseKeyString(%q) = %d, but darwinNamedKeyGaps says macOS cannot reach it",
					name,
					keyCode,
				)
			}

			continue
		}

		means := name
		if resolved, isAlias := keyvocab.ResolveAlias(name); isAlias {
			means = resolved
		}

		want, known := carbonKeyCodes[means]
		if !known {
			t.Errorf(
				"%q has no Carbon key code in carbonKeyCodes and is not in darwinNamedKeyGaps",
				means,
			)

			continue
		}

		if !parsed || keyCode != int(want) {
			t.Errorf("ParseKeyString(%q) = %d, %t, want %d", name, keyCode, parsed, want)
		}
	}
}

func TestSpecialKeyName_VocabularySpelling(t *testing.T) {
	for name, keyCode := range carbonKeyCodes {
		if got := darwin.SpecialKeyName(keyCode); got != name {
			t.Errorf("SpecialKeyName(%d) = %q, want %q", keyCode, got, name)
		}

		if got := darwin.KeyCodeToName(keyCode); got != name {
			t.Errorf("KeyCodeToName(%d) = %q, want %q", keyCode, got, name)
		}
	}

	named := make(map[uint16]bool, len(carbonKeyCodes))
	for _, keyCode := range carbonKeyCodes {
		named[keyCode] = true
	}

	for keyCode, name := range sharedNameKeyCodes {
		if got := darwin.SpecialKeyName(keyCode); got != name {
			t.Errorf("SpecialKeyName(%d) = %q, want %q", keyCode, got, name)
		}

		// A chord asks KeyCodeToName first.
		if got := darwin.KeyCodeToName(keyCode); got != "" && got != name {
			t.Errorf("KeyCodeToName(%d) = %q, want %q or none", keyCode, got, name)
		}

		named[keyCode] = true
	}

	for keyCode := range uint16(128) {
		if named[keyCode] {
			continue
		}

		if got := darwin.SpecialKeyName(keyCode); got != "" {
			t.Errorf("SpecialKeyName(%d) = %q, which carbonKeyCodes does not list", keyCode, got)
		}
	}
}

// A chord's key gets the name Linux and Windows give it, so a Ctrl binding
// fires from the numpad.
func TestChordKeyName(t *testing.T) {
	tests := []struct {
		name    string
		keyCode uint16
		want    string
	}{
		{name: "numpad digit", keyCode: 82, want: "0"},
		{name: "numpad operator", keyCode: 67, want: "*"},
		{name: "numpad equals", keyCode: 81, want: "="},
		{name: "numpad enter", keyCode: 76, want: keyvocab.KeyReturn},
	}

	for _, test := range tests {
		if got := darwin.ChordKeyName(test.keyCode); got != test.want {
			t.Errorf("%s: ChordKeyName(%d) = %q, want %q", test.name, test.keyCode, got, test.want)
		}
	}
}

// With passthrough on, a numpad chord must find the binding on its name, even
// one no main-row key types unshifted. Registered hotkeys stay on the main key.
func TestChordLookupHas(t *testing.T) {
	const ctrlZero = "Ctrl+0"

	tests := []struct {
		name    string
		binding string
		keyCode uint16
		shared  bool
		want    bool
	}{
		{name: "numpad digit", binding: ctrlZero, keyCode: 82, shared: true, want: true},
		{name: "main row key", binding: "Ctrl+Return", keyCode: 36, shared: true, want: true},
		{name: "numpad enter", binding: "Ctrl+Return", keyCode: 76, shared: true, want: true},
		{name: "forward delete", binding: "Ctrl+Delete", keyCode: 117, shared: true, want: true},
		{name: "numpad only character", binding: "Ctrl+*", keyCode: 67, shared: true, want: true},
		{name: "numpad equals", binding: "Ctrl+=", keyCode: 81, shared: true, want: true},
		{name: "other numpad key", binding: ctrlZero, keyCode: 83, shared: true, want: false},
		{name: "registered hotkey", binding: ctrlZero, keyCode: 82, want: false},
	}

	for _, test := range tests {
		got := darwin.ChordLookupHas(test.binding, test.keyCode, test.shared)
		if got != test.want {
			t.Errorf(
				"%s: ChordLookupHas(%q, %d) = %t, want %t",
				test.name,
				test.binding,
				test.keyCode,
				got,
				test.want,
			)
		}
	}
}

// Global hotkeys and key feed read these modifier bits. They match ModifierCmd
// and the rest in eventtap.h.
func TestParseKeyString_Modifiers(t *testing.T) {
	const (
		cmd   = 1 << 0
		shift = 1 << 1
		alt   = 1 << 2
		ctrl  = 1 << 3
	)

	tests := []struct {
		key       string
		modifiers int
		parsed    bool
	}{
		{key: "Cmd+Shift+Space", modifiers: cmd | shift, parsed: true},
		{key: "RightOption+Return", modifiers: alt, parsed: true},
		{key: "LeftCtrl+Alt+Tab", modifiers: ctrl | alt, parsed: true},
		{key: " Ctrl + Escape ", modifiers: ctrl, parsed: true},
		{key: "Shift"},
		{key: "Cmd+"},
		{key: ""},
	}

	for _, test := range tests {
		_, modifiers, parsed := darwin.ParseKeyString(test.key)
		if parsed != test.parsed || (parsed && modifiers != test.modifiers) {
			t.Errorf(
				"ParseKeyString(%q) = %d, %t, want %d, %t",
				test.key,
				modifiers,
				parsed,
				test.modifiers,
				test.parsed,
			)
		}
	}
}
