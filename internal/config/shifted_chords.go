package config

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// shiftedSymbols are the characters Shift types on a US layout. Linux named a
// Shift chord by one of them (Shift+:) until its key names left the Shift
// level out, as macOS and Windows do (Shift+;). Some are a key of their own on
// other layouts (German #), so the warning says "may".
const shiftedSymbols = `~!@#$%^&*()_+{}|:"<>?`

// warnShiftedChords warns about a Shift chord that may be named by the
// character Shift types. That spelling is deprecated and is removed in v2.
// Until then Linux matches it by that character. Windows does for global
// hotkeys, and in a mode for a chord whose only modifier is Shift. macOS never
// does.
func (c *Config) warnShiftedChords(warnings *Warnings) {
	warnShiftedKeys(warnings, "hotkeys", c.Hotkeys.Bindings)

	for idx, appConfig := range c.AppConfigs {
		warnShiftedKeys(warnings, fmt.Sprintf("app_configs[%d].hotkeys", idx), appConfig.Hotkeys)
	}

	for _, mode := range c.modeBindingTables() {
		warnShiftedKeys(warnings, mode.field, mode.table)
	}
}

// warnShiftedKeys warns about each shifted chord bound in table, in key order.
func warnShiftedKeys[V any](warnings *Warnings, field string, table map[string]V) {
	for _, key := range slices.Sorted(maps.Keys(table)) {
		if isShiftedChord(key) {
			warnings.Addf(
				"%s.%s may name the character Shift types rather than its key. "+
					"That spelling is deprecated and is removed in v2. "+
					"Name the key, such as Shift+; for \":\"",
				field, key,
			)
		}
	}
}

// isShiftedChord reports whether chord holds Shift and ends in a character
// Shift types, such as Shift+: or Ctrl+Shift+?.
func isShiftedChord(chord string) bool {
	i := strings.LastIndex(chord, "+")
	if i <= 0 {
		return false
	}

	modifiers, base := chord[:i], chord[i+1:]

	return len(base) == 1 && strings.Contains(shiftedSymbols, base) &&
		slices.ContainsFunc(strings.Split(modifiers, "+"), func(part string) bool {
			return strings.EqualFold(strings.TrimSpace(part), "shift")
		})
}
