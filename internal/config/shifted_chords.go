package config

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
)

// shiftedSymbols maps each character Shift types on a US layout to its key.
var shiftedSymbols = map[string]string{
	"~": "`", "!": "1", "@": "2", "#": "3", "$": "4", "%": "5", "^": "6", "&": "7",
	"*": "8", "(": "9", ")": "0", "_": "-", "{": "[", "}": "]", "|": `\`, ":": ";",
	`"`: "'", "<": ",", ">": ".", "?": "/",
}

// ValidateShiftedChords refuses a Shift chord named by the character Shift
// types (Shift+:), which v2 stopped matching. It also refuses a symbol that is
// a key of its own on another layout (German #), since the layout isn't known
// here.
func (c *Config) ValidateShiftedChords() error {
	err := refuseShiftedKeys("hotkeys", c.Hotkeys.Bindings)
	if err != nil {
		return err
	}

	for idx, appConfig := range c.AppConfigs {
		err := refuseShiftedKeys(fmt.Sprintf("app_configs[%d].hotkeys", idx), appConfig.Hotkeys)
		if err != nil {
			return err
		}
	}

	for _, mode := range c.modeBindingTables() {
		err := refuseShiftedKeys(mode.field, mode.table)
		if err != nil {
			return err
		}
	}

	for idx, chord := range c.General.PassthroughUnboundedKeysBlacklist {
		err := refuseShiftedChord(
			fmt.Sprintf("general.passthrough_unbounded_keys_blacklist[%d]", idx),
			chord,
		)
		if err != nil {
			return err
		}
	}

	return nil
}

// refuseShiftedKeys refuses the first shifted chord bound in table, in key
// order.
func refuseShiftedKeys[V any](field string, table map[string]V) error {
	for _, chord := range slices.Sorted(maps.Keys(table)) {
		err := refuseShiftedChord(field, chord)
		if err != nil {
			return err
		}
	}

	return nil
}

func refuseShiftedChord(field, chord string) error {
	split := strings.LastIndex(chord, "+")
	if split <= 0 {
		return nil
	}

	key, shifted := shiftedSymbols[strings.TrimSpace(chord[split+1:])]

	holdsShift := slices.ContainsFunc(strings.Split(chord[:split], "+"), func(part string) bool {
		return keyvocab.ComparisonModifier(part, "") == keyvocab.ModifierShift
	})
	if !shifted || !holdsShift {
		return nil
	}

	return derrors.Newf(
		derrors.CodeInvalidConfig,
		"%s: %s names the character Shift types, a spelling removed in v2. "+
			"Name the key instead, %s%s on a US layout",
		field, chord, chord[:split+1], key,
	)
}
