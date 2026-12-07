//go:build linux

package linux

import "testing"

// Checks config and live evdev chord spellings canonicalize equal. Device
// reading and callback dispatch aren't tested here.
const wantGridChord = "ctrl+shift+g"

func TestCanonicalChordSignature(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		// The config registers "Ctrl+Shift+G" and the evdev decoder emits
		// "Shift+Ctrl+g". Both must give the same signature or the hotkey never fires.
		{"config grid", "Ctrl+Shift+G", wantGridChord},
		{"live grid (evdev order)", "Shift+Ctrl+g", wantGridChord},
		{"config hints space", "Ctrl+Shift+Space", "ctrl+shift+space"},
		{"live hints space", "Shift+Ctrl+Space", "ctrl+shift+space"},
		{"primary alias", "Primary+Shift+C", "ctrl+shift+c"},
		{"super alias", "Super+L", "cmd+l"},
		{"dedupe + trim", " ctrl + Ctrl + shift + g ", wantGridChord},
		{"bare key", evdevKeyNameEscape, "escape"},
		{"empty", "", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := canonicalChordSignature(tc.in); got != tc.want {
				t.Fatalf("canonicalChordSignature(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestCanonicalBindingSignature_Delete follows macOS, Windows
// and X11. Only the config side folds the name, so the forward delete key matches
// no configured chord.
func TestCanonicalBindingSignature_Delete(t *testing.T) {
	const wantModifiedDelete = "ctrl+shift+" + canonicalKeyBackspace

	cases := []struct {
		name string
		in   string
		want string
	}{
		{"config delete", evdevKeyNameDelete, canonicalKeyBackspace},
		{"config delete with modifiers", "Ctrl+Shift+Delete", wantModifiedDelete},
		{"config backspace", evdevKeyNameBackspace, canonicalKeyBackspace},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := canonicalBindingSignature(tc.in); got != tc.want {
				t.Fatalf("canonicalBindingSignature(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}

	live := canonicalChordSignature(evdevKeyNameDelete)
	if live == canonicalBindingSignature(evdevKeyNameDelete) {
		t.Fatalf(
			"a live forward-delete press canonicalizes to %q, the signature a configured Delete binds",
			live,
		)
	}

	if got := canonicalChordSignature(evdevKeyNameBackspace); got != canonicalKeyBackspace {
		t.Fatalf("live backspace press canonicalizes to %q, want %q", got, canonicalKeyBackspace)
	}
}
