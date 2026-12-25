package config

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
)

// ValidateGrid validates the grid config and warns about key sets that leave
// part of the grid unreachable (see [warnGridKeySets]). written tells typed
// labels from derived ones (see [WrittenConfig]).
func (c *Config) ValidateGrid(warnings *Warnings, written WrittenConfig) error {
	if !c.Grid.Enabled {
		return nil
	}

	if strings.TrimSpace(c.Grid.Characters) == "" {
		return derrors.New(derrors.CodeInvalidConfig, "grid.characters cannot be empty")
	}

	for _, r := range c.Grid.Characters {
		if r > unicode.MaxASCII {
			return derrors.New(
				derrors.CodeInvalidConfig,
				"grid.characters can only contain ASCII characters",
			)
		}
	}

	for _, r := range c.Grid.SublayerKeys {
		if r > unicode.MaxASCII {
			return derrors.New(
				derrors.CodeInvalidConfig,
				"grid.sublayer_keys can only contain ASCII characters",
			)
		}
	}

	err := validateCaptureScope("grid.capture_scope", c.Grid.CaptureScope)
	if err != nil {
		return err
	}

	if c.Grid.MaxLabelLength < domainGrid.MinLabelLength ||
		c.Grid.MaxLabelLength > domainGrid.DefaultMaxLabelLength {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"grid.max_label_length must be between %d and %d",
			domainGrid.MinLabelLength,
			domainGrid.DefaultMaxLabelLength,
		)
	}

	err = validateColors([]colorField{
		{c.Grid.UI.BackgroundColor, "grid.ui.background_color"},
		{c.Grid.UI.TextColor, "grid.ui.text_color"},
		{c.Grid.UI.MatchedTextColor, "grid.ui.matched_text_color"},
		{c.Grid.UI.MatchedBackgroundColor, "grid.ui.matched_background_color"},
		{c.Grid.UI.MatchedBorderColor, "grid.ui.matched_border_color"},
		{c.Grid.UI.BorderColor, "grid.ui.border_color"},
	})
	if err != nil {
		return err
	}

	if c.Grid.UI.FontSize < 1 || c.Grid.UI.FontSize > maxFontSize {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"grid.ui.font_size must be between 1 and %d",
			maxFontSize,
		)
	}

	if c.Grid.UI.BorderWidth < 0 {
		return derrors.New(derrors.CodeInvalidConfig, "grid.ui.border_width must be non-negative")
	}

	err = validateAppConfigsWithCallback(
		"grid",
		c.Grid.AppConfigs,
		scopedAppConfigValidator("grid"),
	)
	if err != nil {
		return err
	}

	c.warnGridKeySets(warnings, written)

	return nil
}

// gridKeySet is one set of grid label characters, plus tooShort, the warning
// tail for a set too short to use. A short grid.characters falls back to a-z,
// short labels cap the grid.
type gridKeySet struct {
	field    string
	keys     string
	tooShort string
}

// derivedGridKeySet is a key set the derivation fills when left empty, plus a
// reader for the same field in the written config. grid.characters is never
// derived.
type derivedGridKeySet struct {
	gridKeySet

	// readWritten reads this field from the written config, which may not
	// exist.
	readWritten func(*Config) string
}

// warnGridKeySets warns about grid label sets that are too short to name every
// row or column, repeat a character, or hold one that can't be typed. These
// warn because the grid still builds, and the labels may be derived (ADR 0002).
// hints.hint_characters refuses the same faults.
//
// grid.sublayer_keys is skipped. Which of its characters are used depends on
// the subgrid size the mode layer picks (domain/grid.SubgridKeys).
//
// It checks the resolved labels (ResolveGridLabels). A derived label's fault
// is reported only under grid.characters, so one mistake warns once.
func (c *Config) warnGridKeySets(warnings *Warnings, written WrittenConfig) {
	warnGridKeySet(warnings, gridKeySet{
		field:    "grid.characters",
		keys:     c.Grid.Characters,
		tooShort: "so the grid is labeled a-z instead",
	})

	// Fallback guess when there is no written config. A label equal to the
	// inferred one was probably inferred (#1281).
	inferred := c.inferredGridKeys()

	for _, labels := range []derivedGridKeySet{
		{
			field: "grid.row_labels", keys: c.Grid.RowLabels,
			readWritten: func(cfg *Config) string { return cfg.Grid.RowLabels },
		},
		{
			field: "grid.col_labels", keys: c.Grid.ColLabels,
			readWritten: func(cfg *Config) string { return cfg.Grid.ColLabels },
		},
	} {
		if !written.wroteDerived(labels.readWritten, labels.keys, inferred) {
			continue
		}

		labels.tooShort = "so the grid is capped to the cells they can name"
		warnGridKeySet(warnings, labels.gridKeySet)
	}
}

// warnGridKeySet warns about one character set. An empty set means "infer" and
// is skipped.
func warnGridKeySet(warnings *Warnings, set gridKeySet) {
	if set.keys == "" {
		return
	}

	chars := []rune(set.keys)

	// Count after removing repeats, as domain/grid.newGridAlphabet does. "aa"
	// is one usable character.
	usable := len(domainGrid.DistinctKeys(set.keys))

	if usable < MinCharactersLength {
		warnings.Addf(
			"%s has %d usable character and needs at least %d, %s",
			set.field, usable, MinCharactersLength, set.tooShort,
		)
	}

	warnDuplicateGridKeys(warnings, set.field, chars)
	warnUntypeableGridKeys(warnings, set.field, chars)
}

// warnDuplicateGridKeys warns once per repeated character, case folded since
// matching is ("aA" repeats). The grid drops repeats (domain/grid.DistinctKeys),
// so the set shrinks. It reports the upper case form the grid draws.
func warnDuplicateGridKeys(warnings *Warnings, field string, chars []rune) {
	seen := make(map[rune]struct{}, len(chars))
	reported := make(map[rune]struct{})

	for _, char := range chars {
		upper := unicode.ToUpper(char)

		_, duplicate := seen[upper]
		if !duplicate {
			seen[upper] = struct{}{}

			continue
		}

		_, done := reported[upper]
		if done {
			continue
		}

		reported[upper] = struct{}{}

		warnings.Addf(
			"%s uses %q more than once. The repeat is dropped, "+
				"so the grid is labeled from fewer characters than the option lists",
			field, upper,
		)
	}
}

// warnUntypeableGridKeys warns about characters a user can't press: whitespace,
// control characters, and anything outside ASCII.
func warnUntypeableGridKeys(warnings *Warnings, field string, chars []rune) {
	reported := make(map[rune]struct{})

	for _, char := range chars {
		if char <= unicode.MaxASCII && unicode.IsPrint(char) && !unicode.IsSpace(char) {
			continue
		}

		if _, done := reported[char]; done {
			continue
		}

		reported[char] = struct{}{}

		warnings.Addf(
			"%s contains %q, which cannot be typed as a grid label, "+
				"so the cells it names cannot be reached",
			field, char,
		)
	}
}

// ValidateMonitorSelect validates the monitor_select configuration.
func (c *Config) ValidateMonitorSelect() error {
	if !c.MonitorSelect.Enabled {
		return nil
	}

	if c.MonitorSelect.Characters == "" {
		return derrors.New(derrors.CodeInvalidConfig, "monitor_select.characters cannot be empty")
	}

	if utf8.RuneCountInString(c.MonitorSelect.Characters) < MinCharactersLength {
		return derrors.New(
			derrors.CodeInvalidConfig,
			"monitor_select.characters must contain at least 2 characters",
		)
	}

	err := validateColors([]colorField{
		{c.MonitorSelect.UI.BackgroundColor, "monitor_select.ui.background_color"},
		{c.MonitorSelect.UI.TextColor, "monitor_select.ui.text_color"},
		{c.MonitorSelect.UI.MatchedTextColor, "monitor_select.ui.matched_text_color"},
		{c.MonitorSelect.UI.BorderColor, "monitor_select.ui.border_color"},
		{c.MonitorSelect.UI.BackdropColor, "monitor_select.ui.backdrop_color"},
		{c.MonitorSelect.UI.SubtitleTextColor, "monitor_select.ui.subtitle_text_color"},
	})
	if err != nil {
		return err
	}

	if c.MonitorSelect.UI.FontSize < 1 || c.MonitorSelect.UI.FontSize > maxFontSize {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"monitor_select.ui.font_size must be between 1 and %d",
			maxFontSize,
		)
	}

	if c.MonitorSelect.UI.SubtitleFontSize < 1 ||
		c.MonitorSelect.UI.SubtitleFontSize > maxFontSize {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"monitor_select.ui.subtitle_font_size must be between 1 and %d",
			maxFontSize,
		)
	}

	return nil
}

// ValidateBisect validates bisect configuration.
func (c *Config) ValidateBisect() error {
	if !c.Bisect.Enabled {
		return nil
	}

	err := validateCaptureScope("bisect.capture_scope", c.Bisect.CaptureScope)
	if err != nil {
		return err
	}

	err = validateRegionGridAnimation(ModeNameBisect, c.Bisect.Animation)
	if err != nil {
		return err
	}

	err = validateRegionGridUI(ModeNameBisect, c.Bisect.UI)
	if err != nil {
		return err
	}

	return validateAppConfigsWithCallback(
		ModeNameBisect,
		c.Bisect.AppConfigs,
		scopedAppConfigValidator(ModeNameBisect),
	)
}

// validateCaptureScope checks one capture_scope field, named in full for
// the message. Empty is accepted and read as the default.
func validateCaptureScope(field, scope string) error {
	switch scope {
	case domain.CaptureScopeWindow, domain.CaptureScopeScreen, "":
		return nil
	default:
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"%s must be %q or %q",
			field, domain.CaptureScopeWindow, domain.CaptureScopeScreen,
		)
	}
}

// scopedAppConfigValidator is a region mode's per app validator. An entry may
// set capture_scope but no hints or scroll fields.
func scopedAppConfigValidator(section string) AppConfigFieldValidator {
	return func(idx int, appConfig *AppConfig) error {
		err := validateCaptureScope(
			fmt.Sprintf("%s.app_configs[%d].capture_scope", section, idx),
			appConfig.CaptureScope,
		)
		if err != nil {
			return err
		}

		return rejectModeSpecificFields(section)(idx, appConfig)
	}
}

// validateRegionGridAnimation checks a region grid section's animation.
func validateRegionGridAnimation(section string, anim RecursiveGridAnimationConfig) error {
	if anim.DurationMS < 0 {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"%s.animation.duration_ms must be non-negative",
			section,
		)
	}

	return nil
}

// validateRegionGridUI checks a region grid section's UI, shared by recursive
// grid and bisect.
func validateRegionGridUI(section string, appearance RecursiveGridUI) error {
	err := validateColors([]colorField{
		{appearance.LineColor, section + ".ui.line_color"},
		{appearance.HighlightColor, section + ".ui.highlight_color"},
		{appearance.TextColor, section + ".ui.text_color"},
		{appearance.LabelBackgroundColor, section + ".ui.label_background_color"},
		{appearance.SubKeyPreviewTextColor, section + ".ui.sub_key_preview_text_color"},
	})
	if err != nil {
		return err
	}

	if appearance.LineWidth < 0 {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"%s.ui.line_width must be non-negative",
			section,
		)
	}

	if appearance.FontSize < 1 || appearance.FontSize > maxFontSize {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"%s.ui.font_size must be between 1 and %d",
			section, maxFontSize,
		)
	}

	// No bound against font_size. A floor above it means "never shrink".
	if appearance.MinFontSize < 1 || appearance.MinFontSize > maxFontSize {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"%s.ui.min_font_size must be between 1 and %d",
			section, maxFontSize,
		)
	}

	if appearance.SubKeyPreviewFontSize < 1 || appearance.SubKeyPreviewFontSize > maxFontSize {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"%s.ui.sub_key_preview_font_size must be between 1 and %d",
			section, maxFontSize,
		)
	}

	if utf8.RuneCountInString(appearance.LabelChar) > 1 {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"%s.ui.label_char must be empty or a single character",
			section,
		)
	}

	if utf8.RuneCountInString(appearance.SubKeyPreviewLabelChar) > 1 {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"%s.ui.sub_key_preview_label_char must be empty or a single character",
			section,
		)
	}

	return nil
}

// ValidateRecursiveGrid validates recursive grid configuration.
func (c *Config) ValidateRecursiveGrid() error {
	if !c.RecursiveGrid.Enabled {
		return nil
	}

	if c.RecursiveGrid.GridCols < DefaultRecursiveGridMinGridCols {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"recursive_grid.grid_cols must be >= %d",
			DefaultRecursiveGridMinGridCols,
		)
	}

	if c.RecursiveGrid.GridRows < DefaultRecursiveGridMinGridRows {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"recursive_grid.grid_rows must be >= %d",
			DefaultRecursiveGridMinGridRows,
		)
	}

	if c.RecursiveGrid.GridCols*c.RecursiveGrid.GridRows < DefaultRecursiveGridMinTotalCells {
		return derrors.New(
			derrors.CodeInvalidConfig,
			"recursive_grid grid must have at least 2 cells (grid_cols * grid_rows >= 2), since a 1x1 grid cannot subdivide",
		)
	}

	if c.RecursiveGrid.MaxDepth < 1 {
		return derrors.New(derrors.CodeInvalidConfig, "recursive_grid.max_depth must be >= 1")
	}

	err := validateCaptureScope("recursive_grid.capture_scope", c.RecursiveGrid.CaptureScope)
	if err != nil {
		return err
	}

	err = validateRegionGridAnimation("recursive_grid", c.RecursiveGrid.Animation)
	if err != nil {
		return err
	}

	expectedKeys := c.RecursiveGrid.GridCols * c.RecursiveGrid.GridRows
	if utf8.RuneCountInString(c.RecursiveGrid.Keys) != expectedKeys {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"recursive_grid.keys must have %d characters",
			expectedKeys,
		)
	}

	for _, layer := range c.RecursiveGrid.Layers {
		if layer.Depth < 0 {
			return derrors.New(
				derrors.CodeInvalidConfig,
				"recursive_grid.layers.depth must be >= 0",
			)
		}

		if layer.GridCols < DefaultRecursiveGridMinGridCols ||
			layer.GridRows < DefaultRecursiveGridMinGridRows {
			return derrors.New(
				derrors.CodeInvalidConfig,
				"recursive_grid.layers grid dimensions must be >= 1",
			)
		}

		if layer.GridCols*layer.GridRows < DefaultRecursiveGridMinTotalCells {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"recursive_grid.layers depth %d must have at least 2 cells (grid_cols * grid_rows >= 2), since a 1x1 grid cannot subdivide",
				layer.Depth,
			)
		}

		if utf8.RuneCountInString(layer.Keys) != layer.GridCols*layer.GridRows {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"recursive_grid.layers depth %d keys length mismatch",
				layer.Depth,
			)
		}
	}

	err = validateRegionGridUI("recursive_grid", c.RecursiveGrid.UI)
	if err != nil {
		return err
	}

	return validateAppConfigsWithCallback(
		"recursive_grid",
		c.RecursiveGrid.AppConfigs,
		scopedAppConfigValidator("recursive_grid"),
	)
}

// ValidateVim validates vim configuration.
func (c *Config) ValidateVim() error {
	if !c.Vim.Enabled {
		return nil
	}

	err := validateCaptureScope("vim.capture_scope", c.Vim.CaptureScope)
	if err != nil {
		return err
	}

	err = validateColors([]colorField{
		{c.Vim.UI.CursorColor, "vim.ui.cursor_color"},
		{c.Vim.UI.SelectionColor, "vim.ui.selection_color"},
		{c.Vim.UI.MatchColor, "vim.ui.match_color"},
		{c.Vim.UI.ContainerColor, "vim.ui.container_color"},
		{c.Vim.UI.StatusBackgroundColor, "vim.ui.status_background_color"},
		{c.Vim.UI.StatusTextColor, "vim.ui.status_text_color"},
	})
	if err != nil {
		return err
	}

	if c.Vim.UI.FontSize < 1 || c.Vim.UI.FontSize > maxFontSize {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"vim.ui.font_size must be between 1 and %d",
			maxFontSize,
		)
	}

	err = validateVimKeymaps(c.Vim.Keymaps)
	if err != nil {
		return err
	}

	return validateAppConfigsWithCallback(
		ModeNameVim,
		c.Vim.AppConfigs,
		scopedAppConfigValidator(ModeNameVim),
	)
}
