//go:build linux && cgo

package linux

import (
	"strconv"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
)

// X11 keysym values from X11/keysym.h. Literals because `go test` rejects cgo
// in in-package test files.
const (
	x11KeysymSpace     = 0x0020 // XK_space
	x11KeysymBackSpace = 0xFF08 // XK_BackSpace
	x11KeysymTab       = 0xFF09 // XK_Tab
	x11KeysymReturn    = 0xFF0D // XK_Return
	x11KeysymEscape    = 0xFF1B // XK_Escape
	x11KeysymHome      = 0xFF50 // XK_Home
	x11KeysymLeft      = 0xFF51 // XK_Left
	x11KeysymUp        = 0xFF52 // XK_Up
	x11KeysymRight     = 0xFF53 // XK_Right
	x11KeysymDown      = 0xFF54 // XK_Down
	x11KeysymPageUp    = 0xFF55 // XK_Page_Up / XK_Prior
	x11KeysymPageDown  = 0xFF56 // XK_Page_Down / XK_Next
	x11KeysymEnd       = 0xFF57 // XK_End
	x11KeysymInsert    = 0xFF63 // XK_Insert
	x11KeysymF1        = 0xFFBE // XK_F1
	x11KeysymF24       = 0xFFD5 // XK_F24
	x11KeysymJ         = 0x006A // XK_j
)

func TestX11KeysymFor_NavigationKeys(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		key  string
		want uint32
	}{
		{name: "page up", key: keyvocab.KeyPageUp, want: x11KeysymPageUp},
		{name: "page down", key: keyvocab.KeyPageDown, want: x11KeysymPageDown},
		{name: "home", key: keyvocab.KeyHome, want: x11KeysymHome},
		{name: "end", key: keyvocab.KeyEnd, want: x11KeysymEnd},
		{name: "lowercased page up", key: "pageup", want: x11KeysymPageUp},
		{name: "lowercased page down", key: "pagedown", want: x11KeysymPageDown},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if got := uint32(x11KeysymFor(testCase.key)); got != testCase.want {
				t.Fatalf("x11KeysymFor(%q) = %#x, want %#x", testCase.key, got, testCase.want)
			}
		})
	}
}

func TestX11KeysymFor_EditingKeys(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		key  string
		want uint32
	}{
		{name: "backspace", key: keyvocab.KeyBackspace, want: x11KeysymBackSpace},
		{name: "lowercased backspace", key: "backspace", want: x11KeysymBackSpace},
		{name: "delete", key: keyvocab.KeyDelete, want: x11KeysymBackSpace},
		{name: "lowercased delete", key: "delete", want: x11KeysymBackSpace},
		{name: "insert", key: keyvocab.KeyInsert, want: x11KeysymInsert},
		{name: "lowercased insert", key: "insert", want: x11KeysymInsert},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if got := uint32(x11KeysymFor(testCase.key)); got != testCase.want {
				t.Fatalf("x11KeysymFor(%q) = %#x, want %#x", testCase.key, got, testCase.want)
			}
		})
	}
}

func TestX11KeysymFor_ExistingSpellings(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		key  string
		want uint32
	}{
		{name: "space", key: keyvocab.KeySpace, want: x11KeysymSpace},
		{name: "return", key: keyvocab.KeyReturn, want: x11KeysymReturn},
		{name: "enter means return", key: keyvocab.KeyEnter, want: x11KeysymReturn},
		{name: "tab", key: keyvocab.KeyTab, want: x11KeysymTab},
		{name: "escape", key: keyvocab.KeyEscape, want: x11KeysymEscape},
		{name: "esc shorthand", key: "esc", want: x11KeysymEscape},
		{name: "lowercased escape", key: "escape", want: x11KeysymEscape},
		{name: "up", key: keyvocab.KeyUp, want: x11KeysymUp},
		{name: "down", key: keyvocab.KeyDown, want: x11KeysymDown},
		{name: "left", key: keyvocab.KeyLeft, want: x11KeysymLeft},
		{name: "right", key: keyvocab.KeyRight, want: x11KeysymRight},
		{name: "single letter", key: "j", want: x11KeysymJ},
		{name: "uppercase single letter", key: "J", want: x11KeysymJ},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if got := uint32(x11KeysymFor(testCase.key)); got != testCase.want {
				t.Fatalf("x11KeysymFor(%q) = %#x, want %#x", testCase.key, got, testCase.want)
			}
		})
	}
}

func TestX11KeysymFor_Symbols(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		key  string
		want uint32
	}{
		{name: "grave", key: "`", want: 0x0060},
		{name: "minus", key: "-", want: 0x002D},
		{name: "equal", key: "=", want: 0x003D},
		{name: "left bracket", key: "[", want: 0x005B},
		{name: "right bracket", key: "]", want: 0x005D},
		{name: "backslash", key: `\`, want: 0x005C},
		{name: "semicolon", key: ";", want: 0x003B},
		{name: "apostrophe", key: "'", want: 0x0027},
		{name: "comma", key: ",", want: 0x002C},
		{name: "period", key: ".", want: 0x002E},
		{name: "slash", key: "/", want: 0x002F},
		{name: "shifted semicolon", key: ":", want: 0x003A},
		{name: "shifted minus", key: "_", want: 0x005F},
		{name: "shifted slash", key: "?", want: 0x003F},
		{name: "shifted grave", key: "~", want: 0x007E},
		{name: "shifted one", key: "!", want: 0x0021},
		{name: "digit", key: "0", want: 0x0030},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if got := uint32(x11KeysymFor(testCase.key)); got != testCase.want {
				t.Fatalf("x11KeysymFor(%q) = %#x, want %#x", testCase.key, got, testCase.want)
			}
		})
	}
}

func TestX11KeysymFor_FunctionKeys(t *testing.T) {
	t.Parallel()

	functionKeys := functionKeyNames(t)

	for index, key := range functionKeys {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			want := uint32(x11KeysymF1 + index)

			for _, spelling := range []string{key, strings.ToLower(key)} {
				if got := uint32(x11KeysymFor(spelling)); got != want {
					t.Fatalf("x11KeysymFor(%q) = %#x, want %#x", spelling, got, want)
				}
			}
		})
	}

	last := functionKeys[len(functionKeys)-1]
	if got := uint32(x11KeysymFor(last)); got != x11KeysymF24 {
		t.Fatalf("last function key %q = %#x, want %#x", last, got, x11KeysymF24)
	}
}

func TestX11KeysymFor_AllNamedKeys(t *testing.T) {
	t.Parallel()

	for _, key := range keyvocab.NamedKeys() {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			if x11KeysymFor(key) == 0 {
				t.Fatalf("named key %q resolves to no X11 keysym", key)
			}
		})
	}
}

// functionKeyNames returns the function keys the vocabulary declares, in F1..Fn
// order.
func functionKeyNames(t *testing.T) []string {
	t.Helper()

	byNumber := make(map[int]string)
	highest := 0

	for _, key := range keyvocab.NamedKeys() {
		if !strings.HasPrefix(key, "F") {
			continue
		}

		number, err := strconv.Atoi(strings.TrimPrefix(key, "F"))
		if err != nil || number < 1 {
			continue
		}

		byNumber[number] = key
		highest = max(highest, number)
	}

	if highest == 0 {
		t.Fatal("no function keys found in the named-key vocabulary")
	}

	names := make([]string, 0, highest)

	for number := 1; number <= highest; number++ {
		key, ok := byNumber[number]
		if !ok {
			t.Fatalf("function key range has a hole at F%d", number)
		}

		names = append(names, key)
	}

	return names
}
