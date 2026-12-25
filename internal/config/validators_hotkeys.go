package config

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
)

var validModifiers = map[string]bool{
	"Primary":     true,
	"Cmd":         true,
	"Command":     true,
	"Super":       true,
	"Meta":        true,
	"Ctrl":        true,
	"Control":     true,
	"Alt":         true,
	"Shift":       true,
	"Option":      true,
	"RightCmd":    true,
	"RightCtrl":   true,
	"RightAlt":    true,
	"RightOption": true,
	"RightShift":  true,
	"LeftCmd":     true,
	"LeftCtrl":    true,
	"LeftAlt":     true,
	"LeftOption":  true,
	"LeftShift":   true,
}

// primaryModifierNames are what Primary may stand for. Shift is excluded since
// modes read Shift chords as typed input. Sided names are excluded since the
// hotkey backends ignore the side.
var primaryModifierNames = []string{
	keyvocab.ModifierDisplayCmd, "Command", keyvocab.ModifierDisplaySuper, "Meta",
	keyvocab.ModifierDisplayCtrl, "Control", keyvocab.ModifierDisplayAlt, "Option",
}

const minModifierComboParts = 2

func (p PrimaryModifierConfig) validate() error {
	for _, entry := range PerPlatform[string](p).entries() {
		if !slices.ContainsFunc(primaryModifierNames, func(name string) bool {
			return strings.EqualFold(name, strings.TrimSpace(entry.value))
		}) {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"general.primary_modifier.%s must be one of %s, got %q",
				entry.platform,
				strings.Join(primaryModifierNames, ", "),
				entry.value,
			)
		}
	}

	return nil
}

func isValidModifier(mod string) bool {
	return validModifiers[mod]
}

// ValidateHotkeys validates per-mode hotkey syntax and actions.
func (c *Config) ValidateHotkeys() error {
	type modeTable struct {
		modeName string
		table    map[string]StringOrStringArray
	}

	sections := c.ModeSections()
	modeHotkeys := make([]modeTable, 0, len(sections))

	for _, section := range sections {
		modeHotkeys = append(modeHotkeys, modeTable{section.Name, *section.Hotkeys})
	}

	modeHotkeys = slices.Grow(modeHotkeys, len(c.Modes))

	for name, mode := range c.Modes {
		modeHotkeys = append(modeHotkeys, modeTable{customModeField(name), mode.Hotkeys})
	}

	for _, mode := range modeHotkeys {
		err := validateHotkeyTable(mode.modeName+".hotkeys", mode.table)
		if err != nil {
			return err
		}
	}

	return c.checkHotkeysConflicts()
}

func validateHotkeyTable(fieldPrefix string, table map[string]StringOrStringArray) error {
	for key, actions := range table {
		fieldName := fmt.Sprintf("%s.%s", fieldPrefix, key)

		err := ValidateHotkey(key, fieldName)
		if err != nil {
			return err
		}

		if len(actions) == 0 {
			return derrors.Newf(derrors.CodeInvalidConfig, "%s cannot be empty", fieldName)
		}

		if len(actions) == 1 && actions[0] == DisabledSentinel {
			continue
		}

		for actionIndex, actionStr := range actions {
			trimmed := strings.TrimSpace(actionStr)
			if trimmed == "" {
				return derrors.Newf(
					derrors.CodeInvalidConfig,
					"%s[%d] cannot be empty",
					fieldName,
					actionIndex,
				)
			}

			err := validateHotkeyActionString(trimmed)
			if err != nil {
				return derrors.Newf(
					derrors.CodeInvalidConfig,
					"%s[%d]: %v",
					fieldName,
					actionIndex,
					err,
				)
			}
		}
	}

	return nil
}

func (c *Config) checkHotkeysConflicts() error {
	type modeTable struct {
		modeName string
		table    map[string]StringOrStringArray
	}

	sections := c.ModeSections()
	modes := make([]modeTable, 0, len(sections))

	for _, section := range sections {
		modes = append(modes, modeTable{section.Name, *section.Hotkeys})
	}

	modes = slices.Grow(modes, len(c.Modes))

	for name, mode := range c.Modes {
		modes = append(modes, modeTable{customModeField(name), mode.Hotkeys})
	}

	for _, mode := range modes {
		err := checkHotkeyConflicts(mode.modeName+".hotkeys", mode.table, c.General.PrimaryModifier)
		if err != nil {
			return err
		}
	}

	for name, mode := range c.Modes {
		for idx, appConfig := range mode.AppConfigs {
			err := checkHotkeyConflicts(
				fmt.Sprintf(
					"%s.hotkeys merged with %s.app_configs[%d] (%s)",
					customModeField(name),
					customModeField(name),
					idx,
					appConfig.BundleID,
				),
				c.HotkeysForModeAndApp(name, appConfig.BundleID),
				c.General.PrimaryModifier,
			)
			if err != nil {
				return err
			}
		}
	}

	for _, section := range sections {
		if section.AppConfigs == nil {
			continue
		}

		for idx, appConfig := range *section.AppConfigs {
			err := checkHotkeyConflicts(
				fmt.Sprintf(
					"%s.hotkeys merged with %s.app_configs[%d] (%s)",
					section.Name,
					section.Name,
					idx,
					appConfig.BundleID,
				),
				c.HotkeysForModeAndApp(section.Name, appConfig.BundleID),
				c.General.PrimaryModifier,
			)
			if err != nil {
				return err
			}
		}
	}

	// Merged global hotkeys for each [[app_configs]] entry.
	for idx, appConfig := range c.AppConfigs {
		merged := c.GlobalHotkeysForApp(appConfig.BundleID)
		if merged == nil {
			continue
		}

		table := make(map[string]StringOrStringArray, len(merged))
		for k, v := range merged {
			table[k] = StringOrStringArray(v)
		}

		err := checkHotkeyConflicts(
			fmt.Sprintf(
				"hotkeys merged with app_configs[%d] (%s)",
				idx,
				appConfig.BundleID,
			),
			table,
			c.General.PrimaryModifier,
		)
		if err != nil {
			return err
		}
	}

	return nil
}

func checkHotkeyConflicts(
	fieldPrefix string,
	table map[string]StringOrStringArray,
	primary PrimaryModifierConfig,
) error {
	seen := map[string]string{}
	for key := range table {
		normalized := primary.NormalizeKey(key)
		if prev, ok := seen[normalized]; ok {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"%s has duplicate bindings (%q and %q)",
				fieldPrefix,
				prev,
				key,
			)
		}

		seen[normalized] = key
	}

	// A single character binding shadows any two letter sequence starting
	// with it, since the runtime tries direct matches (phase 2) before
	// sequence starts (phase 3).
	//
	// Sequences are identified on the original key, as in ValidateHotkey.
	// Named keys like "Up" are all letters but not sequences.
	for key := range table {
		normalized := primary.NormalizeKey(key)
		if len(normalized) != 1 {
			continue
		}

		for seqKey := range table {
			if len(seqKey) != 2 || !IsAllLetters(seqKey) || IsValidNamedKey(seqKey) {
				continue
			}

			normalizedSeq := primary.NormalizeKey(seqKey)
			if strings.HasPrefix(normalizedSeq, normalized) {
				return derrors.Newf(
					derrors.CodeInvalidConfig,
					"%s has a prefix conflict: single-key binding %q shadows sequence %q. The single key is always matched first at runtime, so the sequence can never fire",
					fieldPrefix,
					key,
					seqKey,
				)
			}
		}
	}

	return nil
}

// ValidateHotkey validates hotkey format (single key, named key, modifier combo, or two letter sequence).
func ValidateHotkey(hotkey, fieldName string) error {
	if strings.TrimSpace(hotkey) == "" {
		return derrors.Newf(derrors.CodeInvalidConfig, "%s cannot be empty", fieldName)
	}

	// Vim style two letter sequences.
	if len(hotkey) == 2 && IsAllLetters(hotkey) {
		return nil
	}

	if strings.Contains(hotkey, "+") {
		return validateModifierCombo(hotkey, fieldName)
	}

	if IsValidNamedKey(hotkey) {
		return nil
	}

	if len(hotkey) == 1 {
		r, _ := utf8.DecodeRuneInString(hotkey)
		if r > unicode.MaxASCII {
			return derrors.Newf(derrors.CodeInvalidConfig, "%s must be ASCII", fieldName)
		}

		return nil
	}

	return derrors.Newf(
		derrors.CodeInvalidConfig,
		"%s has invalid key format: %s",
		fieldName,
		hotkey,
	)
}

func validateModifierCombo(key, fieldName string) error {
	parts := strings.Split(key, "+")
	if len(parts) < minModifierComboParts {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"%s has invalid modifier combo: %s",
			fieldName,
			key,
		)
	}

	for i := range len(parts) - 1 {
		mod := strings.TrimSpace(parts[i])
		if !isValidModifier(mod) {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"%s has invalid modifier '%s'",
				fieldName,
				mod,
			)
		}
	}

	last := strings.TrimSpace(parts[len(parts)-1])
	if last == "" {
		return derrors.Newf(derrors.CodeInvalidConfig, "%s has empty key in combo", fieldName)
	}

	if !IsValidNamedKey(last) && len(last) != 1 {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"%s has invalid key '%s' in modifier combo",
			fieldName,
			last,
		)
	}

	return nil
}

// validateActionChain validates a comma separated chain such as
// "left_click,left_click". Chains run at one point, so only mouse button
// actions are allowed (see handleActionChain).
func validateActionChain(chain string) error {
	for name := range strings.SplitSeq(chain, ",") {
		trimmed := strings.TrimSpace(name)
		if trimmed == "" {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"empty action in comma-separated list: %s",
				chain,
			)
		}

		if !action.IsKnownName(action.Name(trimmed)) {
			return derrors.Newf(derrors.CodeInvalidConfig, "unknown action subcommand: %s", trimmed)
		}

		// Known names with no executable type (sleep, feed, reset, ...) can't
		// chain either, so a ToType failure here is a chain error.
		actionType, err := action.Name(trimmed).ToType()
		if err != nil || !actionType.IsMouseButton() {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"%s cannot be used in an action chain, which takes only mouse button actions",
				trimmed,
			)
		}
	}

	return nil
}

func validateHotkeyActionString(actionStr string) error {
	trimmed := strings.TrimSpace(actionStr)
	if trimmed == "" {
		return derrors.New(derrors.CodeInvalidConfig, "action cannot be empty")
	}

	if strings.HasPrefix(trimmed, action.PrefixExec+" ") {
		return nil
	}

	if after, ok := strings.CutPrefix(trimmed, "action "); ok {
		args := strings.Fields(strings.TrimSpace(after))
		if len(args) == 0 {
			return derrors.New(derrors.CodeInvalidConfig, "missing action subcommand")
		}

		name := args[0]

		removedErr := action.RefuseRemoved(name)
		if removedErr != nil {
			return removedErr
		}

		if strings.Contains(name, ",") {
			return validateActionChain(name)
		}

		if action.IsKnownName(action.Name(name)) {
			return nil
		}

		return derrors.Newf(derrors.CodeInvalidConfig, "unknown action subcommand: %s", name)
	}

	// Mode commands may carry flags (e.g. "hints --action left_click"). Only
	// the command word is checked here. ValidateModeCommands reads the flags.
	cmd := strings.Fields(trimmed)[0]

	if _, isMode := modecmd.LookupMode(cmd); isMode {
		return nil
	}

	switch cmd {
	case "toggle-screen-share", CmdToggleCursorFollowSelection,
		"toggle-scroll-invert",
		"config",
		// "run" steps are quoted strings the runtime splits, so each is
		// validated when the sequence runs.
		CmdRun,
		// ValidateMacros checks "macro" against the [macros] table.
		CmdMacro:
		return nil
	default:
		return derrors.Newf(derrors.CodeInvalidConfig, "unknown command: %s", trimmed)
	}
}
