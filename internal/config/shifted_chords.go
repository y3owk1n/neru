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
// Until then Linux matches it by that character, and so do Windows global
// hotkeys. macOS never does.
func (c *Config) warnShiftedChords(warnings *Warnings) {
	tables := make([]modeBindingTable, 0, len(c.AppConfigs)+1)
	tables = append(
		tables,
		modeBindingTable{field: "hotkeys", table: hotkeyTable(c.Hotkeys.Bindings)},
	)

	for idx, appConfig := range c.AppConfigs {
		tables = append(tables, modeBindingTable{
			field: fmt.Sprintf("app_configs[%d].hotkeys", idx),
			table: appConfig.Hotkeys,
		})
	}

	for _, table := range append(tables, c.modeBindingTables()...) {
		for _, key := range slices.Sorted(maps.Keys(table.table)) {
			if isShiftedChord(key) {
				warnings.Addf(
					"%s.%s may name the character Shift types rather than its key. "+
						"That spelling is deprecated and is removed in v2. "+
						"Name the key, such as Shift+; for \":\"",
					table.field, key,
				)
			}
		}
	}
}

// hotkeyTable gives [hotkeys] the shape of the other binding tables. Only
// the keys are read.
func hotkeyTable(bindings map[string][]string) map[string]StringOrStringArray {
	table := make(map[string]StringOrStringArray, len(bindings))
	for key := range bindings {
		table[key] = nil
	}

	return table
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
