//go:build !darwin

package systray

import "github.com/y3owk1n/neru/v2/internal/adapter/systray/icon"

// trayIconFor returns the icon bytes and template flag. Windows and Linux
// hosts draw bytes as is, so they get the colored tile (the white macOS glyph
// would be invisible). Paused is the same tile greyed out.
func trayIconFor(enabled bool) ([]byte, bool) {
	if enabled {
		return icon.Brand, false
	}

	return icon.BrandPaused(), false
}
