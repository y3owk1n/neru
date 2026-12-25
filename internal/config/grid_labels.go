package config

import (
	"strings"

	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
)

// GridCharacters returns grid.characters, or hints.hint_characters when it's
// blank. ValidateGrid refuses a blank grid.characters, so the fallback is only
// a floor. Every grid construction goes through this so labels agree.
func (c *Config) GridCharacters() string {
	if strings.TrimSpace(c.Grid.Characters) == "" {
		return c.Hints.HintCharacters
	}

	return c.Grid.Characters
}

// GridOptions returns the resolved inputs used to construct a grid.
func (c *Config) GridOptions() domainGrid.Options {
	return domainGrid.Options{
		Characters:     c.GridCharacters(),
		RowLabels:      c.Grid.RowLabels,
		ColLabels:      c.Grid.ColLabels,
		MaxLabelLength: c.Grid.MaxLabelLength,
	}
}

// inferredGridKeys is what an empty grid.row_labels, grid.col_labels or
// grid.sublayer_keys resolves to: the grid characters in drawn case, or a-z
// when that set is too small.
//
// The derivation and the validator share it. A matching value was probably
// inferred, so the validator blames grid.characters. Only [WrittenConfig] can
// tell for sure (#1281).
func (c *Config) inferredGridKeys() string {
	keys, _ := domainGrid.ResolveLabels(c.GridCharacters(), "", "")

	return keys
}

// ResolveGridLabels fills grid.row_labels and grid.col_labels with the labels
// the grid is drawn with. Empty means infer from the characters. It runs after
// the config and override files are merged, so the default stays "".
//
// A second run can't re-infer, since filled labels look user-written. A
// runtime field change starts from the written config (loader.ApplyFieldChange).
// Call it only on a Config no other goroutine can see yet.
func (c *Config) ResolveGridLabels() {
	c.Grid.RowLabels, c.Grid.ColLabels = domainGrid.ResolveLabels(
		c.GridCharacters(),
		c.Grid.RowLabels,
		c.Grid.ColLabels,
	)
}
