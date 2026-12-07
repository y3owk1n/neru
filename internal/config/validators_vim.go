package config

import (
	"maps"
	"slices"

	"github.com/y3owk1n/fude/vim"

	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/screentext"
)

// validateVimKeymaps refuses mappings vim mode can't make: unknown keys,
// Escape, an empty target, or an unknown <Plug> command. It also refuses two
// spellings of one sequence ("<Space>j" and "<space>j"), since either could
// win.
func validateVimKeymaps(keymaps VimKeymaps) error {
	for _, table := range []struct {
		field    string
		mappings map[string]string
	}{
		{"vim.keymaps.normal", keymaps.Normal},
		{"vim.keymaps.visual", keymaps.Visual},
	} {
		spelled := map[string]string{}

		for _, from := range slices.Sorted(maps.Keys(table.mappings)) {
			err := screentext.CheckMapping(from, table.mappings[from])
			if err != nil {
				return derrors.Newf(derrors.CodeInvalidConfig, "%s %q: %v", table.field, from, err)
			}

			notation := vim.Notation(from)
			if other, ok := spelled[notation]; ok {
				return derrors.Newf(derrors.CodeInvalidConfig,
					"%s %q: maps the same keys as %q", table.field, from, other)
			}

			spelled[notation] = from
		}
	}

	return nil
}
