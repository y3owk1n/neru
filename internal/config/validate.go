package config

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/keyvocab"
)

// Validate reports only what stops the config loading. It collects no
// warnings and passes the zero [WrittenConfig].
func (c *Config) Validate() error {
	return c.ValidateWithWarnings(nil, WrittenConfig{})
}

// ValidateWithWarnings validates the config the daemon will run on, derived
// values included, and adds settings that load but won't work to warnings. A
// nil warnings discards them. written lets a warning name the line the user
// wrote (see [WrittenConfig]).
func (c *Config) ValidateWithWarnings(warnings *Warnings, written WrittenConfig) error {
	if c == nil {
		return derrors.New(derrors.CodeInvalidConfig, "configuration cannot be nil")
	}

	err := c.ValidateFinite()
	if err != nil {
		return err
	}

	err = c.ValidateGeneral(warnings)
	if err != nil {
		return err
	}

	err = c.ValidateTheme()
	if err != nil {
		return err
	}

	err = c.ValidateModes()
	if err != nil {
		return err
	}

	err = c.ValidateMonitorSelect()
	if err != nil {
		return err
	}

	err = c.ValidateModeIndicator()
	if err != nil {
		return err
	}

	err = c.ValidateHints(warnings)
	if err != nil {
		return err
	}

	err = c.ValidateLogging()
	if err != nil {
		return err
	}

	err = c.ValidateScroll()
	if err != nil {
		return err
	}

	err = c.ValidateAppConfigs()
	if err != nil {
		return err
	}

	err = validateHotkeysAppConfigs("app_configs", c.AppConfigs)
	if err != nil {
		return err
	}

	err = c.ValidateGrid(warnings, written)
	if err != nil {
		return err
	}

	err = c.ValidateRecursiveGrid()
	if err != nil {
		return err
	}

	err = c.ValidateBisect()
	if err != nil {
		return err
	}

	err = c.ValidateVim()
	if err != nil {
		return err
	}

	err = c.ValidateVirtualPointer()
	if err != nil {
		return err
	}

	err = c.ValidateMouseAction()
	if err != nil {
		return err
	}

	err = c.ValidateStickyModifiers()
	if err != nil {
		return err
	}

	err = c.ValidateSmoothCursor()
	if err != nil {
		return err
	}

	err = c.ValidateSmoothScroll()
	if err != nil {
		return err
	}

	err = c.ValidateHeldRepeat(warnings)
	if err != nil {
		return err
	}

	err = c.ValidateHotkeyBindings()
	if err != nil {
		return err
	}

	// Declared modes are checked before their tables. A table error can then
	// refer to a mode that is already known to be valid.
	err = c.ValidateCustomModes()
	if err != nil {
		return err
	}

	err = c.ValidateHotkeys()
	if err != nil {
		return err
	}

	err = c.ValidateHooks(warnings)
	if err != nil {
		return err
	}

	// After the hotkey tables, which it reads for chords that shadow a label.
	err = c.ValidateSelectWith()
	if err != nil {
		return err
	}

	// The two config walks go last. Both read action strings through
	// eachBindingAction, which needs the tables checked for shape first. Their
	// relative order doesn't matter. TestBindingWalksEndLadder in
	// internal/architecture fails if a step runs after them.
	err = c.ValidateMacros()
	if err != nil {
		return err
	}

	return c.ValidateModeCommands(warnings)
}

// ValidateHotkeyBindings validates the top-level [hotkeys] key format and action strings.
func (c *Config) ValidateHotkeyBindings() error {
	// Refuse two keys that normalize the same, as checkHotkeysConflicts does
	// for per-mode hotkeys.
	seen := make(map[string]string, len(c.Hotkeys.Bindings))

	for key, actions := range c.Hotkeys.Bindings {
		fieldName := "hotkeys." + key
		if strings.TrimSpace(key) == "" {
			return derrors.New(
				derrors.CodeInvalidConfig,
				"hotkeys contains an empty key",
			)
		}

		normalized := c.General.PrimaryModifier.NormalizeKey(key)
		if prev, ok := seen[normalized]; ok {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"hotkeys has duplicate bindings (%q and %q)",
				prev,
				key,
			)
		}

		seen[normalized] = key

		err := ValidateHotkey(key, fieldName)
		if err != nil {
			return err
		}

		if len(actions) == 0 {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"%s cannot have an empty action list",
				fieldName,
			)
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

// ValidateGeneral validates general settings, and warns about each deprecated
// shell key that is set.
func (c *Config) ValidateGeneral(warnings *Warnings) error {
	err := c.General.PrimaryModifier.validate()
	if err != nil {
		return err
	}

	for _, entry := range c.General.KBLayoutToUse.entries() {
		if entry.value != "" && strings.TrimSpace(entry.value) == "" {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"general.kb_layout_to_use.%s cannot be whitespace-only",
				entry.platform,
			)
		}
	}

	for index, key := range c.General.PassthroughUnboundedKeysBlacklist {
		fieldName := fmt.Sprintf("general.passthrough_unbounded_keys_blacklist[%d]", index)

		err := ValidateHotkey(key, fieldName)
		if err != nil {
			return err
		}

		if !keyvocab.HasPassthroughModifier(key) {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"%s must include Cmd, Ctrl, Alt, or Option: %s",
				fieldName,
				key,
			)
		}
	}

	return c.General.validateShell(warnings)
}

// ValidateModeIndicator validates the mode indicator configuration.
func (c *Config) ValidateModeIndicator() error {
	if c.ModeIndicator.UI.FontSize < 1 || c.ModeIndicator.UI.FontSize > maxFontSize {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"mode_indicator.ui.font_size must be between 1 and %d",
			maxFontSize,
		)
	}

	err := validateMinValue(c.ModeIndicator.UI.BorderWidth, 0, "mode_indicator.ui.border_width")
	if err != nil {
		return err
	}

	err = validateMinValue(c.ModeIndicator.UI.PaddingX, -1, "mode_indicator.ui.padding_x")
	if err != nil {
		return err
	}

	err = validateMinValue(c.ModeIndicator.UI.PaddingY, -1, "mode_indicator.ui.padding_y")
	if err != nil {
		return err
	}

	err = validateMinValue(c.ModeIndicator.UI.BorderRadius, -1, "mode_indicator.ui.border_radius")
	if err != nil {
		return err
	}

	err = validateColors([]colorField{
		{c.ModeIndicator.UI.BackgroundColor, "mode_indicator.ui.background_color"},
		{c.ModeIndicator.UI.TextColor, "mode_indicator.ui.text_color"},
		{c.ModeIndicator.UI.BorderColor, "mode_indicator.ui.border_color"},
	})
	if err != nil {
		return err
	}

	// Validate per-mode color overrides (only when non-empty).
	modes := []struct {
		cfg  ModeIndicatorModeConfig
		name string
	}{
		{c.ModeIndicator.Scroll, ModeNameScroll},
		{c.ModeIndicator.Hints, ModeNameHints},
		{c.ModeIndicator.Grid, ModeNameGrid},
		{c.ModeIndicator.RecursiveGrid, ModeNameRecursiveGrid},
		{c.ModeIndicator.Bisect, ModeNameBisect},
		{c.ModeIndicator.Vim, ModeNameVim},
	}

	for _, mode := range modes {
		err = validateColors([]colorField{
			{mode.cfg.BackgroundColor, "mode_indicator." + mode.name + ".background_color"},
			{mode.cfg.TextColor, "mode_indicator." + mode.name + ".text_color"},
			{mode.cfg.BorderColor, "mode_indicator." + mode.name + ".border_color"},
		})
		if err != nil {
			return err
		}
	}

	return nil
}

// ValidateModes validates that at least one mode is enabled.
func (c *Config) ValidateModes() error {
	if !c.Hints.Enabled && !c.Grid.Enabled && !c.RecursiveGrid.Enabled && !c.Bisect.Enabled &&
		!c.Vim.Enabled {
		return derrors.New(
			derrors.CodeInvalidConfig,
			"at least one mode must be enabled: hints.enabled, grid.enabled, recursive_grid.enabled, "+
				"bisect.enabled, or vim.enabled",
		)
	}

	return nil
}

// ValidateLogging validates the logging configuration.
func (c *Config) ValidateLogging() error {
	validLogLevels := map[string]bool{
		"debug": true,
		"info":  true,
		"warn":  true,
		"error": true,
	}
	if !validLogLevels[c.Logging.LogLevel] {
		return derrors.New(
			derrors.CodeInvalidConfig,
			"log_level must be one of: debug, info, warn, error",
		)
	}

	return nil
}

// validateMinValue validates that a value is at least the minimum.
func validateMinValue(value int, minimum int, fieldName string) error {
	if value < minimum {
		return derrors.New(
			derrors.CodeInvalidConfig,
			fieldName+" must be at least "+strconv.Itoa(minimum),
		)
	}

	return nil
}

// ValidateScroll validates the scroll configuration.
func (c *Config) ValidateScroll() error {
	err := validateMinValue(c.Scroll.ScrollStep, 1, "scroll.scroll_step")
	if err != nil {
		return err
	}

	err = validateMinValue(c.Scroll.ScrollStepHalf, 1, "scroll.scroll_step_half")
	if err != nil {
		return err
	}

	err = validateMinValue(c.Scroll.ScrollStepFull, 1, "scroll.scroll_step_full")
	if err != nil {
		return err
	}

	return validateScrollAppConfigs("scroll", c.Scroll.AppConfigs)
}
