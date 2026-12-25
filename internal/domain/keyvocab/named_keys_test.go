package keyvocab_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
)

// Spellings the tests assert against, written out by hand. key* constants are
// display forms as a config writes them, name* constants the lowercase inputs a
// caller may pass.
const (
	keyReturn    = "Return"
	keyEnter     = "Enter"
	keyEscape    = "Escape"
	keyDelete    = "Delete"
	keyLeft      = "Left"
	keyBackspace = "Backspace"
	keyInsert    = "Insert"
	keyPageDown  = "PageDown"

	nameEnter     = "enter"
	nameBackspace = "backspace"
	nameInsert    = "insert"
	namePageDown  = "pagedown"
	nameEsc       = "esc"
)

// documentedNamedKeys is the vocabulary as docs/reference/configuration.md
// lists it, written out by hand.
func documentedNamedKeys() []string {
	keys := []string{
		"Space", keyReturn, keyEnter, keyEscape, "Tab", keyDelete, keyBackspace,
		"Up", "Down", keyLeft, "Right", "Home", "End", "PageUp", keyPageDown,
		keyInsert,
	}
	for index := 1; index <= 24; index++ {
		keys = append(keys, "F"+strconv.Itoa(index))
	}

	return keys
}

func TestNamedKeys_DocumentedSet(t *testing.T) {
	t.Parallel()

	want := documentedNamedKeys()
	slices.Sort(want)

	if got := keyvocab.NamedKeys(); !slices.Equal(got, want) {
		t.Errorf("NamedKeys() = %v, want %v", got, want)
	}
}

func TestIsNamedKey_TheDeclaredSet(t *testing.T) {
	t.Parallel()

	for _, name := range documentedNamedKeys() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if !keyvocab.IsNamedKey(name) {
				t.Errorf("IsNamedKey(%q) = false, want true", name)
			}

			if !keyvocab.IsNamedKey(strings.ToLower(name)) {
				t.Errorf("IsNamedKey(%q) = false, want true", strings.ToLower(name))
			}
		})
	}
}

// CapsLock is left out on purpose (ADR 0008).
func TestIsNamedKey_OutsideTheSet(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"F0", "F25", nameEsc, "Esc", "CapsLock", "", "Meh"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if keyvocab.IsNamedKey(name) {
				t.Errorf("IsNamedKey(%q) = true, want false", name)
			}
		})
	}
}

func TestNamedKeyDisplay_KeepsSpelling(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   string
		want string
	}{
		{in: namePageDown, want: keyPageDown},
		{in: "UP", want: "Up"},
		{in: "f1", want: "F1"},
		{in: nameEnter, want: keyEnter},
		{in: nameBackspace, want: keyBackspace},
		{in: nameInsert, want: keyInsert},
	}

	for _, testCase := range tests {
		t.Run(testCase.in, func(t *testing.T) {
			t.Parallel()

			got, ok := keyvocab.NamedKeyDisplay(testCase.in)
			if !ok || got != testCase.want {
				t.Errorf(
					"NamedKeyDisplay(%q) = (%q, %t), want (%q, true)",
					testCase.in, got, ok, testCase.want,
				)
			}
		})
	}

	if got, ok := keyvocab.NamedKeyDisplay("nope"); ok || got != "nope" {
		t.Errorf(`NamedKeyDisplay("nope") = (%q, %t), want ("nope", false)`, got, ok)
	}
}

func TestResolveAlias_MeansAnotherKey(t *testing.T) {
	t.Parallel()

	aliases := map[string]string{
		keyEnter:      keyReturn,
		nameEnter:     keyReturn,
		keyBackspace:  keyDelete,
		nameBackspace: keyDelete,
		nameEsc:       keyEscape,
		"ESC":         keyEscape,
	}

	for spelling, want := range aliases {
		t.Run(spelling, func(t *testing.T) {
			t.Parallel()

			got, ok := keyvocab.ResolveAlias(spelling)
			if !ok || got != want {
				t.Errorf("ResolveAlias(%q) = (%q, %t), want (%q, true)", spelling, got, ok, want)
			}
		})
	}

	for _, notAnAlias := range []string{keyReturn, keyDelete, keyEscape, "Up", "j", ""} {
		if got, ok := keyvocab.ResolveAlias(notAnAlias); ok {
			t.Errorf("ResolveAlias(%q) = (%q, true), want ok = false", notAnAlias, got)
		}
	}
}

func TestIsFunctionKey(t *testing.T) {
	t.Parallel()

	tests := []struct {
		key  string
		want bool
	}{
		{key: "F1", want: true},
		{key: "f13", want: true},
		{key: "F24", want: true},
		{key: "Shift+F5", want: true},
		{key: "Cmd+F2", want: true},
		{key: "F0"},
		{key: "F25"},
		{key: "F05"},
		{key: "F"},
		{key: "f"},
		{key: "Shift+M"},
		{key: "Escape"},
	}

	for _, test := range tests {
		t.Run(test.key, func(t *testing.T) {
			t.Parallel()

			if got := keyvocab.IsFunctionKey(test.key); got != test.want {
				t.Errorf("IsFunctionKey(%q) = %v, want %v", test.key, got, test.want)
			}
		})
	}
}
