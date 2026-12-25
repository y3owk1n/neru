//go:build linux

package linux

import (
	"sort"
	"strings"

	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

// Chords become an order independent signature so config bindings and live
// evdev keys compare equal. These are the base key spellings both sides use.
const (
	canonicalKeyReturn    = "return"
	canonicalKeySpace     = "space"
	canonicalKeyTab       = "tab"
	canonicalKeyEscape    = "escape"
	canonicalKeyBackspace = "backspace"

	// canonicalKeyDelete is how a configured "Delete" arrives.
	// canonicalBindingBaseKey folds it to canonicalKeyBackspace.
	canonicalKeyDelete = "delete"
)

// canonicalBindingSignature is canonicalChordSignature for a config chord. In
// [hotkeys] "Delete" means backspace on every platform (kVK_Delete on macOS,
// VK_BACK on Windows, XK_BackSpace on X11), so it folds to that signature.
// Live presses don't fold, so forward delete matches nothing, as elsewhere.
func canonicalBindingSignature(chord string) string {
	return chordSignature(chord, canonicalBindingBaseKey)
}

// canonicalChordSignature normalizes a chord such as "Ctrl+Shift+G" or
// "Shift+Ctrl+g" to "ctrl+shift+g". Modifiers are lowercased, deduplicated and
// sorted, and the base key is normalized.
func canonicalChordSignature(chord string) string {
	return chordSignature(chord, canonicalBaseKey)
}

// chordSignature is the shared normalization. baseKey spells the base key.
func chordSignature(chord string, baseKey func(string) string) string {
	chord = strings.TrimSpace(chord)
	if chord == "" {
		return ""
	}

	parts := strings.Split(chord, "+")

	base := baseKey(parts[len(parts)-1])
	if base == "" {
		return ""
	}

	mods := make([]string, 0, len(parts)-1)
	seen := make(map[string]bool, len(parts))

	for _, part := range parts[:len(parts)-1] {
		mod := canonicalModifierToken(part)
		if mod == "" || seen[mod] {
			continue
		}

		seen[mod] = true
		mods = append(mods, mod)
	}

	sort.Strings(mods)

	if len(mods) == 0 {
		return base
	}

	return strings.Join(mods, "+") + "+" + base
}

// canonicalModifierToken maps modifier spellings to one of four tokens. A
// "primary" that still arrives resolves to general.primary_modifier.
func canonicalModifierToken(token string) string {
	switch strings.ToLower(strings.TrimSpace(token)) {
	case "primary":
		return canonicalModifierToken(action.PrimaryModifier().Canonical())
	case evdevModifierShift:
		return evdevModifierShift
	case evdevModifierCtrl, evdevModifierAliasControl:
		return evdevModifierCtrl
	case evdevModifierAlt, evdevModifierAliasOption, "opt":
		return evdevModifierAlt
	case evdevModifierCmd, "command", evdevModifierAliasSuper, "meta", "win", "windows":
		return evdevModifierCmd
	default:
		return ""
	}
}

// canonicalBindingBaseKey is canonicalBaseKey plus the "Delete" to backspace
// fold.
func canonicalBindingBaseKey(base string) string {
	switch strings.ToLower(strings.TrimSpace(base)) {
	case canonicalKeyDelete:
		return canonicalKeyBackspace
	default:
		return canonicalBaseKey(base)
	}
}

// canonicalBaseKey normalizes the base key. Single characters are lowercased
// and common named keys get one spelling.
func canonicalBaseKey(base string) string {
	lowered := strings.ToLower(strings.TrimSpace(base))

	switch lowered {
	case "":
		return ""
	case canonicalKeyReturn, "enter":
		return canonicalKeyReturn
	case canonicalKeySpace, "spacebar":
		return canonicalKeySpace
	case canonicalKeyTab:
		return canonicalKeyTab
	case canonicalKeyEscape, "esc":
		return canonicalKeyEscape
	case canonicalKeyBackspace:
		return canonicalKeyBackspace
	default:
		return lowered
	}
}
