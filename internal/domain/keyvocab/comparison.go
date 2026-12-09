package keyvocab

import (
	"runtime"
	"slices"
	"strings"

	"github.com/y3owk1n/neru/internal/domain/action"
	"github.com/y3owk1n/neru/internal/domain/parity"
)

// What NormalizeKeyForComparison returns for the control characters a tap
// sends for these keys. Other named keys compare in lowercase.
const (
	KeyNameEscape = "escape"
	KeyNameReturn = "return"
	KeyNameTab    = "tab"
	KeyNameSpace  = "space"
	KeyNameDelete = "delete"
)

// The modifier spellings CanonicalHotkeyForPlatform writes.
const (
	ModifierDisplayCmd   = "Cmd"
	ModifierDisplayCtrl  = "Ctrl"
	ModifierDisplayAlt   = "Alt"
	ModifierDisplaySuper = "Super"
)

const minimumModifierParts = 2

// NormalizeKeyForComparison puts escape sequences and key names into one form,
// so "\x1b" and "escape" match and "q" matches "Q". Fullwidth CJK characters
// become halfwidth ASCII. Primary resolves to the modifier
// action.UsePrimaryModifier published.
func NormalizeKeyForComparison(key string) string {
	return NormalizeKeyWithPrimary(key, publishedPrimaryToken())
}

// NormalizeKeyWithPrimary is NormalizeKeyForComparison with Primary resolved
// to the given token, such as "cmd". Config uses it while a config is still
// loading.
func NormalizeKeyWithPrimary(key, primary string) string {
	// Fullwidth first, so U+3000 becomes " " and then "space".
	key = normalizeFullwidthChars(key)
	key = strings.ToLower(key)

	switch key {
	case "\x1b":
		return KeyNameEscape
	case "\r":
		return KeyNameReturn
	case "\t":
		return KeyNameTab
	case " ":
		return KeyNameSpace
	case "\x08", "\x7f":
		// macOS Delete (above Return) sends \x7f. \x08 is ASCII BS.
		return KeyNameDelete
	}

	// The tap emits canonical names, so an alias binding must resolve too.
	key = normalizeKeyAliases(key)

	key = normalizeModifierAliasesInCombo(key, primary)

	return key
}

// HasPassthroughModifier reports whether the key has a modifier that may pass
// through to the OS while a mode is active. Shift alone doesn't count, since
// modes use it.
func HasPassthroughModifier(key string) bool {
	parts := strings.Split(NormalizeKeyForComparison(key), "+")
	if len(parts) < minimumModifierParts {
		return false
	}

	for _, part := range parts[:len(parts)-1] {
		trimmed := strings.TrimSpace(part)
		switch trimmed {
		case ModifierCmd, ModifierCtrl, ModifierAlt:
			return true
		}
	}

	return false
}

// TypedChord is key with its base key swapped for the character it types,
// when a Shift chord types another character (Shift+; types ":"). Else "".
// Linux named Shift chords that way before Shift left key names. Matching
// that spelling is deprecated and is removed in v2.
func TypedChord(key, text string) string {
	split := strings.LastIndex(key, "+")
	if text == "" || text == "+" || split <= 0 ||
		!strings.Contains(strings.ToLower(key[:split]), ModifierShift) {
		return ""
	}

	if strings.EqualFold(key[split+1:], text) {
		return ""
	}

	return key[:split+1] + text
}

// ComparisonModifier resolves a modifier spelling to its comparison token,
// with "primary" resolving to primary. Unlike CanonicalModifier it knows sided
// spellings ("leftcmd") and returns a non-modifier trimmed and lowercased.
func ComparisonModifier(token, primary string) string {
	switch strings.TrimSpace(strings.ToLower(token)) {
	case "primary":
		return primary
	case ModifierCmd, "command", "super", "meta", "rightcmd", "leftcmd":
		return ModifierCmd
	case ModifierCtrl, "control", "rightctrl", "leftctrl":
		return ModifierCtrl
	case ModifierAlt, "option", "rightalt", "leftalt", "rightoption", "leftoption":
		return ModifierAlt
	case ModifierShift, "rightshift", "leftshift":
		return ModifierShift
	default:
		return strings.TrimSpace(strings.ToLower(token))
	}
}

// publishedPrimaryToken is the comparison token of the modifier
// action.UsePrimaryModifier published.
func publishedPrimaryToken() string {
	mod := action.PrimaryModifier()
	if mod == action.ModCmd {
		return ModifierCmd
	}

	if mod == action.ModAlt {
		return ModifierAlt
	}

	return ModifierCtrl
}

// normalizeKeyAliases resolves an alias in the base key (after the last "+")
// to lowercase comparison form, so "cmd+backspace" becomes "cmd+delete".
//
// A deliberate near miss of NormalizeKey (ADR 0007). That one gives display
// form and trims, and comparison must not trim.
func normalizeKeyAliases(key string) string {
	idx := strings.LastIndex(key, "+")
	prefix, base := key[:idx+1], key[idx+1:]

	if means, isAlias := ResolveAlias(base); isAlias {
		return prefix + strings.ToLower(means)
	}

	return key
}

// normalizeModifierAliasesInCombo resolves each modifier to its platform token
// and sorts them, since taps differ in modifier order. A combo with a
// non-modifier segment ("ctrl++") keeps its order.
func normalizeModifierAliasesInCombo(key, primary string) string {
	parts := strings.Split(key, "+")
	if len(parts) < minimumModifierParts {
		return key
	}

	allModifiers := true

	for idx := range len(parts) - 1 {
		parts[idx] = ComparisonModifier(parts[idx], primary)

		switch parts[idx] {
		case ModifierCmd, ModifierCtrl, ModifierAlt, ModifierShift:
		default:
			allModifiers = false
		}
	}

	if allModifiers {
		slices.Sort(parts[:len(parts)-1])
	}

	return strings.Join(parts, "+")
}

func displayModifierTokenForOS(token, goos string) string {
	switch token {
	case ModifierCmd:
		if parity.Platform(goos) == parity.Darwin {
			return ModifierDisplayCmd
		}

		return ModifierDisplaySuper
	case ModifierCtrl:
		return ModifierDisplayCtrl
	case ModifierAlt:
		return ModifierDisplayAlt
	case ModifierShift:
		return "Shift"
	default:
		return token
	}
}

// CanonicalHotkeyForPlatform rewrites aliases like "Primary" into the tokens
// this platform's backend expects.
func CanonicalHotkeyForPlatform(hotkey string) string {
	return canonicalHotkey(hotkey, publishedPrimaryToken(), runtime.GOOS)
}

func canonicalHotkey(hotkey, primary, goos string) string {
	if hotkey == "" {
		return hotkey
	}

	parts := strings.Split(hotkey, "+")

	for idx := range len(parts) - 1 {
		parts[idx] = displayModifierTokenForOS(ComparisonModifier(parts[idx], primary), goos)
	}

	last := strings.TrimSpace(parts[len(parts)-1])
	if canonical, ok := NamedKeyDisplay(last); ok {
		parts[len(parts)-1] = canonical
	} else {
		parts[len(parts)-1] = last
	}

	return strings.Join(parts, "+")
}

// normalizeFullwidthChars maps fullwidth CJK characters (U+FF01 to U+FF5E) to
// halfwidth ASCII, so keys work under CJK input methods.
func normalizeFullwidthChars(key string) string {
	const (
		fullwidthStart  = 0xFF01 // Fullwidth exclamation mark
		fullwidthEnd    = 0xFF5E // Fullwidth tilde
		halfwidthOffset = 0xFEE0 // Difference between fullwidth and halfwidth
		fullwidthSpace  = 0x3000 // CJK fullwidth space
	)

	return strings.Map(func(char rune) rune {
		switch {
		case char >= fullwidthStart && char <= fullwidthEnd:
			return char - halfwidthOffset
		case char == fullwidthSpace:
			return ' '
		default:
			return char
		}
	}, key)
}
