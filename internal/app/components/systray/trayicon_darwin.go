//go:build darwin

package systray

import "github.com/y3owk1n/neru/v2/internal/adapter/systray/icon"

// trayIconFor returns the icon bytes and template flag. macOS gets template
// glyphs so the menu bar can theme them.
func trayIconFor(enabled bool) ([]byte, bool) {
	if enabled {
		return icon.Template, true
	}

	return icon.TemplateDisabled, true
}
