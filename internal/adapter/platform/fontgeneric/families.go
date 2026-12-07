package fontgeneric

// Families are one platform's concrete families for the generic aliases, for
// example Helvetica Neue for sans on macOS and DejaVu Sans on Linux.
type Families struct {
	// Sans is used for sans-serif aliases and the empty name.
	Sans string
	// Serif is used for serif aliases.
	Serif string
	// Mono is used for monospace aliases.
	Mono string
}

// Resolve returns this platform's family for a generic alias, or the trimmed
// name for anything else.
func (f Families) Resolve(family string) string {
	asked, trimmed := parse(family)

	switch asked {
	case classSans:
		return f.Sans
	case classSerif:
		return f.Serif
	case classMono:
		return f.Mono
	case classNamed:
		return trimmed
	default:
		return trimmed
	}
}
