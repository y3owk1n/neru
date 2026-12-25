//go:build integration && linux && cgo

package linux

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/ports"
)

// missingFamily is a family no machine has. The test checks it's absent so the
// fallback case means something.
const missingFamily = "Neru No Such Font Family 4f2a"

func TestFontconfigResolver_GenericAliases(t *testing.T) {
	// fontgeneric decides which spellings are generic. Here each must resolve to an
	// installed family.
	aliases := []string{
		"", "sans", "Sans Serif", "sans-serif", "sans_serif",
		"serif", "mono", "monospace",
	}

	installed := installedFamilies(t)
	resolver := NewFontResolver()

	for _, alias := range aliases {
		name := alias
		if name == "" {
			name = "empty"
		}

		t.Run(name, func(t *testing.T) {
			got := resolver.Resolve(alias)

			if !isInstalled(installed, got) {
				t.Fatalf(
					"Resolve(%q) = %q, which no installed family matches; a "+
						"generic alias must resolve to a family this machine has",
					alias,
					got,
				)
			}
		})
	}
}

func TestFontconfigResolver_InstalledFamily(t *testing.T) {
	installed := installedFamilies(t)
	family := aFamilyWorthRespelling(t, installed)
	resolver := NewFontResolver()

	// Respellings separate the two rules. Fontconfig matches them all (it ignores
	// case and blanks) and reports its own capitalisation. The port returns the name
	// the caller wrote.
	cases := map[string]string{
		family:                              family,
		"  " + family + "  ":                family,
		strings.ToLower(family):             strings.ToLower(family),
		strings.ReplaceAll(family, " ", ""): strings.ReplaceAll(family, " ", ""),
	}

	for input, want := range cases {
		t.Run(input, func(t *testing.T) {
			if got := resolver.Resolve(input); got != want {
				t.Fatalf("Resolve(%q) = %q, want %q", input, got, want)
			}
		})
	}
}

func TestFontconfigResolver_MissingFamily(t *testing.T) {
	installed := installedFamilies(t)
	if isInstalled(installed, missingFamily) {
		t.Skipf("%q is installed here; the fallback cannot be exercised", missingFamily)
	}

	// Names stock fontconfig substitutes. With none installed, fontconfig returns
	// another family's name for each, which differs from the generic fallback.
	substituted := []string{"Helvetica", "Arial", "Times New Roman", "Courier New"}

	resolver := NewFontResolver()
	want := theResolvedGeneric(t, installed, resolver)

	missing := []string{missingFamily}

	for _, family := range substituted {
		if !isInstalled(installed, family) {
			missing = append(missing, family)
		}
	}

	for _, family := range missing {
		t.Run(family, func(t *testing.T) {
			got := resolver.Resolve(family)

			if got != want {
				t.Fatalf(
					"Resolve(%q) = %q, want the resolved generic %q — a family "+
						"that is not installed falls back to the generic, not "+
						"to whatever fontconfig would substitute for it",
					family,
					got,
					want,
				)
			}

			if !isInstalled(installed, got) {
				t.Fatalf("Resolve(%q) = %q, which no installed family matches", family, got)
			}
		})
	}
}

// theResolvedGeneric is the family a missing one falls back to. That's the Linux
// sans baseline when installed, stated outright. Only when the baseline is
// missing does it ask the resolver, since fontconfig's substitute varies by
// machine.
func theResolvedGeneric(t *testing.T, installed []string, resolver ports.FontResolver) string {
	t.Helper()

	if isInstalled(installed, defaultLinuxSans) {
		return defaultLinuxSans
	}

	return resolver.Resolve("sans")
}

// installedFamilies lists installed families with fc-list, apart from the code
// under test. Skips when fontconfig reports nothing.
func installedFamilies(t *testing.T) []string {
	t.Helper()

	_, lookErr := exec.LookPath("fc-list")
	if lookErr != nil {
		t.Skipf("fc-list is not installed, so what fontconfig has cannot be read: %v", lookErr)
	}

	listed, listErr := exec.CommandContext(
		t.Context(), "fc-list", "--format", "%{family}\n",
	).Output()
	if listErr != nil {
		t.Fatalf("fc-list error = %v", listErr)
	}

	var families []string

	for line := range strings.SplitSeq(string(listed), "\n") {
		// A font with several family names prints them on one comma separated line.
		for family := range strings.SplitSeq(line, ",") {
			if trimmed := strings.TrimSpace(family); trimmed != "" {
				families = append(families, trimmed)
			}
		}
	}

	if len(families) == 0 {
		t.Skip("no fonts are installed on this machine")
	}

	return families
}

// aFamilyWorthRespelling returns an installed family with capitals to lower and
// a space to remove, so its respellings differ from fontconfig's string.
func aFamilyWorthRespelling(t *testing.T, installed []string) string {
	t.Helper()

	for _, family := range installed {
		if family != strings.ToLower(family) && strings.Contains(family, " ") {
			return family
		}
	}

	t.Skip("no installed family has both capitals and a space to respell")

	return ""
}

// isInstalled reports whether family is installed, ignoring case and blanks
// like fontconfig.
func isInstalled(installed []string, family string) bool {
	for _, candidate := range installed {
		if sameFamily(candidate, family) {
			return true
		}
	}

	return false
}

// sameFamily compares family names ignoring case and blanks, like fontconfig.
func sameFamily(a, b string) bool {
	fold := func(name string) string {
		return strings.ToLower(strings.ReplaceAll(name, " ", ""))
	}

	return fold(a) == fold(b)
}
