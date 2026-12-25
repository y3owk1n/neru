package fontgeneric_test

import (
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/fontgeneric"
)

// testFamilies is a made-up set of a platform's three families. The values
// match no real backend, so a pass can't come from agreeing with one.
var testFamilies = fontgeneric.Families{
	Sans:  "Test Sans",
	Serif: "Test Serif",
	Mono:  "Test Mono",
}

func TestFamilies_GenericAliases(t *testing.T) {
	// Case, outer whitespace and the separator are ignored. An empty name means sans.
	cases := map[string]string{
		"":            testFamilies.Sans,
		"   ":         testFamilies.Sans,
		"sans":        testFamilies.Sans,
		"Sans":        testFamilies.Sans,
		"SANS":        testFamilies.Sans,
		"  sans  ":    testFamilies.Sans,
		"sansserif":   testFamilies.Sans,
		"sans serif":  testFamilies.Sans,
		"sans-serif":  testFamilies.Sans,
		"sans_serif":  testFamilies.Sans,
		"Sans Serif":  testFamilies.Sans,
		"SANS_SERIF":  testFamilies.Sans,
		"serif":       testFamilies.Serif,
		"Serif":       testFamilies.Serif,
		"  serif  ":   testFamilies.Serif,
		"mono":        testFamilies.Mono,
		"Mono":        testFamilies.Mono,
		"monospace":   testFamilies.Mono,
		"Monospace":   testFamilies.Mono,
		"mono space":  testFamilies.Mono,
		"mono-space":  testFamilies.Mono,
		"mono_space":  testFamilies.Mono,
		"   mono   ":  testFamilies.Mono,
		"MONO  SPACE": testFamilies.Mono,
	}

	for written, want := range cases {
		t.Run(written, func(t *testing.T) {
			if got := testFamilies.Resolve(written); got != want {
				t.Fatalf("Resolve(%q) = %q, want %q", written, got, want)
			}
		})
	}
}

func TestFamilies_NamedTrimmed(t *testing.T) {
	// A named family passes through with outer whitespace trimmed. The platform
	// decides whether it exists.
	cases := map[string]string{
		"  Arial  ":        "Arial",
		"\tJetBrains Mono": "JetBrains Mono",
		"SF Mono\n":        "SF Mono",
		// Only the outside is trimmed.
		"Helvetica  Neue": "Helvetica  Neue",
		// Generic only when it's the whole name.
		"sans2":    "sans2",
		"serifish": "serifish",
	}

	for written, want := range cases {
		t.Run(written, func(t *testing.T) {
			if got := testFamilies.Resolve(written); got != want {
				t.Fatalf("Resolve(%q) = %q, want %q", written, got, want)
			}
		})
	}
}
