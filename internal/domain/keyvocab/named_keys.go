package keyvocab

import (
	"slices"
	"strconv"
	"strings"
)

// The named keys, in display form. Neru binds these and single characters.
const (
	KeySpace     = "Space"
	KeyReturn    = "Return"
	KeyEnter     = "Enter" // means Return
	KeyEscape    = "Escape"
	KeyTab       = "Tab"
	KeyDelete    = "Delete"
	KeyBackspace = "Backspace" // means Delete
	KeyUp        = "Up"
	KeyDown      = "Down"
	KeyLeft      = "Left"
	KeyRight     = "Right"
	KeyHome      = "Home"
	KeyEnd       = "End"
	KeyPageUp    = "PageUp"
	KeyPageDown  = "PageDown"
	// KeyInsert has no macOS keycode, so it only binds on Linux and Windows.
	// Kept shared like F21 to F24.
	KeyInsert = "Insert"
)

// shorthandEscape resolves to Escape but isn't a named key. A keystroke "esc"
// matches Escape, while a binding written "esc" is refused.
const shorthandEscape = "esc"

// functionKeyCount is the top function key. F21 to F24 have no macOS keycode
// but stay so one config validates on every platform.
const functionKeyCount = 24

// CapsLock is left out on purpose (ADR 0008).
var namedKeys = buildNamedKeys()

// namedKeyAliases maps a spelling to the named key it means. Enter and
// Backspace are also named keys, so a diagnostic can echo what was written.
var namedKeyAliases = map[string]string{
	KeyEnter:        KeyReturn,
	KeyBackspace:    KeyDelete,
	shorthandEscape: KeyEscape,
}

// Lowercase indexes of the named keys and aliases.
var (
	namedKeyDisplay = lowercaseIndex(namedKeys)
	aliasTargets    = lowercaseAliases(namedKeyAliases)
)

func buildNamedKeys() []string {
	keys := []string{
		KeySpace,
		KeyReturn,
		KeyEnter,
		KeyEscape,
		KeyTab,
		KeyDelete,
		KeyBackspace,
		KeyUp,
		KeyDown,
		KeyLeft,
		KeyRight,
		KeyHome,
		KeyEnd,
		KeyPageUp,
		KeyPageDown,
		KeyInsert,
	}

	for index := 1; index <= functionKeyCount; index++ {
		keys = append(keys, "F"+strconv.Itoa(index))
	}

	return keys
}

func lowercaseIndex(keys []string) map[string]string {
	index := make(map[string]string, len(keys))
	for _, key := range keys {
		index[strings.ToLower(key)] = key
	}

	return index
}

func lowercaseAliases(aliases map[string]string) map[string]string {
	index := make(map[string]string, len(aliases))
	for alias, means := range aliases {
		index[strings.ToLower(alias)] = means
	}

	return index
}

// IsNamedKey reports whether name is a named key, ignoring case. Single
// characters and modifier combos aren't.
func IsNamedKey(name string) bool {
	_, ok := namedKeyDisplay[strings.ToLower(name)]

	return ok
}

// IsFunctionKey reports whether key's base key, after any modifiers, is F1 to
// F24, ignoring case. A function key types nothing, so no mode reads it as
// input.
func IsFunctionKey(key string) bool {
	parts := strings.Split(key, "+")
	base := strings.TrimSpace(parts[len(parts)-1])

	number, ok := strings.CutPrefix(strings.ToUpper(base), "F")
	if !ok {
		return false
	}

	index, err := strconv.Atoi(number)

	return err == nil && strconv.Itoa(index) == number && index >= 1 && index <= functionKeyCount
}

// NamedKeyDisplay returns the display spelling of a named key ("pagedown" is
// "PageDown"). An alias keeps its spelling, so "enter" is "Enter". Use
// ResolveAlias for the key it means. Unknown names come back unchanged with ok
// false.
func NamedKeyDisplay(name string) (string, bool) {
	display, ok := namedKeyDisplay[strings.ToLower(name)]
	if !ok {
		return name, false
	}

	return display, true
}

// ResolveAlias returns the named key an alias means, in display form ("enter"
// means "Return"). ok is false for anything that isn't an alias.
func ResolveAlias(name string) (string, bool) {
	means, ok := aliasTargets[strings.ToLower(name)]

	return means, ok
}

// NamedKeys returns every named key in display form, sorted. A test compares
// it with a written list, so a new key goes in that list too.
func NamedKeys() []string {
	keys := slices.Clone(namedKeys)
	slices.Sort(keys)

	return keys
}
