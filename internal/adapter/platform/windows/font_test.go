//go:build windows

package windows

import "testing"

const (
	arial      = "Arial"
	arialUpper = "ARIAL"
)

func TestWinFontResolver_GenericAliases(t *testing.T) {
	// platform/fontgeneric decides which spellings are generic. These are what
	// each means on Windows.
	cases := map[string]string{
		"":           defaultWindowsSans,
		"sans":       defaultWindowsSans,
		"Sans Serif": defaultWindowsSans,
		"sans_serif": defaultWindowsSans,
		"serif":      defaultWindowsSerif,
		"Monospace":  defaultWindowsMono,
		"   mono   ": defaultWindowsMono,
	}
	for input, want := range cases {
		t.Run(input, func(t *testing.T) {
			fontResolver := NewFontResolver()
			if got := fontResolver.Resolve(input); got != want {
				t.Fatalf("Resolve(%q) = %q, want %q", input, got, want)
			}
		})
	}
}

func TestWinFontResolver_InstalledFamily(t *testing.T) {
	// A family GDI has resolves to the trimmed name, case kept. Arial and
	// Courier New ship with every Windows.
	cases := map[string]string{
		arial:         arial,
		arialUpper:    arialUpper,
		"  Arial  ":   arial,
		"Courier New": "Courier New",
	}
	for input, want := range cases {
		t.Run(input, func(t *testing.T) {
			fontResolver := NewFontResolver()
			if got := fontResolver.Resolve(input); got != want {
				t.Fatalf("Resolve(%q) = %q, want %q", input, got, want)
			}
		})
	}
}

func TestWinFontResolver_MissingFamily(t *testing.T) {
	// A family GDI doesn't have falls back to sans, per
	// docs/reference/configuration.md (Fonts).
	cases := []string{
		"Neru Test Font That Does Not Exist",
		"Neru Missing Serif",
		"Neru Missing Mono",
	}
	for _, input := range cases {
		t.Run(input, func(t *testing.T) {
			fontResolver := NewFontResolver()
			if got := fontResolver.Resolve(input); got != defaultWindowsSans {
				t.Fatalf("Resolve(%q) = %q, want %q", input, got, defaultWindowsSans)
			}
		})
	}
}

func TestWinFontResolver_KeepsSpelling(t *testing.T) {
	// Caching must keep the caller's spelling. platform/fontcache has the
	// shared rule. This tests that Windows uses it.
	fontResolver := NewFontResolver()
	if got := fontResolver.Resolve(arial); got != arial {
		t.Fatalf("Resolve(%q) = %q, want %q", arial, got, arial)
	}

	if got := fontResolver.Resolve(arialUpper); got != arialUpper {
		t.Fatalf("Resolve(%q) = %q, want %q", arialUpper, got, arialUpper)
	}
}
