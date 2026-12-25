package tap

import (
	"strings"

	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
)

// Modifier names in canonical chord order.
const (
	modifierShift = "shift"
	modifierCtrl  = "ctrl"
	modifierAlt   = "alt"
	modifierCmd   = "cmd"
)

// CanonicalChord normalizes a modifier chord for passthrough matching. It
// resolves aliases, lowercases, and orders modifiers shift+ctrl+alt+cmd with
// the base key last. Use it on both config entries and runtime chords.
func CanonicalChord(chord string) string {
	normalized := keyvocab.NormalizeKeyForComparison(strings.TrimSpace(chord))
	if normalized == "" {
		return ""
	}

	parts := strings.Split(normalized, "+")
	base := strings.TrimSpace(parts[len(parts)-1])

	var hasShift, hasCtrl, hasAlt, hasCmd bool

	for _, part := range parts[:len(parts)-1] {
		switch keyvocab.CanonicalModifier(part) {
		case modifierShift:
			hasShift = true
		case modifierCtrl:
			hasCtrl = true
		case modifierAlt:
			hasAlt = true
		case modifierCmd:
			hasCmd = true
		}
	}

	var builder strings.Builder

	for _, mod := range []struct {
		held bool
		name string
	}{
		{hasShift, modifierShift},
		{hasCtrl, modifierCtrl},
		{hasAlt, modifierAlt},
		{hasCmd, modifierCmd},
	} {
		if mod.held {
			builder.WriteString(mod.name)
			builder.WriteByte('+')
		}
	}

	builder.WriteString(base)

	return builder.String()
}

// CanonicalChordSet builds a set of chords normalized by CanonicalChord.
func CanonicalChordSet(chords []string) map[string]struct{} {
	set := make(map[string]struct{}, len(chords))

	for _, chord := range chords {
		if canonical := CanonicalChord(chord); canonical != "" {
			set[canonical] = struct{}{}
		}
	}

	return set
}
