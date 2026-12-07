package fontgeneric

import "strings"

// class is what a font family name asks for.
type class int

const (
	// classNamed is a specific family such as "JetBrains Mono", passed to the
	// font system as is.
	classNamed class = iota
	// classSans is the platform's sans-serif face. The empty name maps here.
	classSans
	// classSerif is the platform's serif face.
	classSerif
	// classMono is the platform's monospaced face.
	classMono
)

// separators are stripped from a name before matching generic aliases.
var separators = strings.NewReplacer(" ", "", "-", "", "_", "")

// parse classifies a font family name and returns it trimmed. Matching
// ignores case, surrounding whitespace and separators, so "sans serif",
// "Sans-Serif", "sans_serif" and "SANSSERIF" all mean sans. The empty name
// means sans too.
func parse(family string) (class, string) {
	trimmed := strings.TrimSpace(family)

	switch separators.Replace(strings.ToLower(trimmed)) {
	case "", "sans", "sansserif":
		return classSans, trimmed
	case "serif":
		return classSerif, trimmed
	case "mono", "monospace":
		return classMono, trimmed
	default:
		return classNamed, trimmed
	}
}
