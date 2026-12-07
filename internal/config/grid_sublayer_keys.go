package config

import (
	"strings"
)

// ResolveSublayerKeys fills an empty grid.sublayer_keys with the grid's label
// characters. The overlay draws these keys and the mode layer accepts them, so
// both read the resolved value. The overlay only sees GridConfig.
//
// Like ResolveGridLabels it runs after the files are merged and can't
// re-infer. Call it only on a Config no other goroutine can see yet.
func (c *Config) ResolveSublayerKeys() {
	if strings.TrimSpace(c.Grid.SublayerKeys) != "" {
		return
	}

	// Use the label characters, which fall back to grid.DefaultCharacters
	// when grid.characters is blank or too short. A blank set would give a
	// keyless subgrid. `neru config set --no-reload` skips ValidateGrid.
	c.Grid.SublayerKeys = c.inferredGridKeys()
}
