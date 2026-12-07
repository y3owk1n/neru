//go:build darwin

package darwin

import "testing"

func TestNSFontResolver_GenericAliases(t *testing.T) {
	// fontgeneric decides which spellings are generic. This tests what each maps to on macOS.
	cases := map[string]string{
		"":           defaultDarwinSans,
		"sans":       defaultDarwinSans,
		"Sans Serif": defaultDarwinSans,
		"sans_serif": defaultDarwinSans,
		"serif":      defaultDarwinSerif,
		"Monospace":  defaultDarwinMono,
		"   mono   ": defaultDarwinMono,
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
