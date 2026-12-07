//go:build linux

package linux

import "testing"

func TestLinuxFamilies_GenericAliases(t *testing.T) {
	// fontgeneric decides which spellings are generic. This tests what each maps to on Linux.
	cases := map[string]string{
		"":           defaultLinuxSans,
		"sans":       defaultLinuxSans,
		"Sans Serif": defaultLinuxSans,
		"sans_serif": defaultLinuxSans,
		"serif":      defaultLinuxSerif,
		"Monospace":  defaultLinuxMono,
		"   mono   ": defaultLinuxMono,
	}

	for input, want := range cases {
		t.Run(input, func(t *testing.T) {
			if got := linuxFamilies.Resolve(input); got != want {
				t.Fatalf("Resolve(%q) = %q, want %q", input, got, want)
			}
		})
	}
}

func TestLinuxFamilies_NamedTrimmed(t *testing.T) {
	// Other names go to fontconfig with only outer whitespace trimmed.
	cases := map[string]string{
		"JetBrains Mono": "JetBrains Mono",
		"Comic Sans MS":  "Comic Sans MS",
		"  DejaVu Sans ": "DejaVu Sans",
	}

	for input, want := range cases {
		t.Run(input, func(t *testing.T) {
			if got := linuxFamilies.Resolve(input); got != want {
				t.Fatalf("Resolve(%q) = %q, want %q", input, got, want)
			}
		})
	}
}

func TestDefaultForMapped_Baseline(t *testing.T) {
	// If fontconfig can't find the family, a mapped baseline is kept and anything
	// else falls back to sans. Input is the already mapped family.
	cases := map[string]string{
		defaultLinuxSans:  defaultLinuxSans,
		defaultLinuxSerif: defaultLinuxSerif,
		defaultLinuxMono:  defaultLinuxMono,
		"Iosevka":         defaultLinuxSans,
		"":                defaultLinuxSans,
	}

	for input, want := range cases {
		t.Run(input, func(t *testing.T) {
			if got := defaultForMapped(input); got != want {
				t.Fatalf("defaultForMapped(%q) = %q, want %q", input, got, want)
			}
		})
	}
}
