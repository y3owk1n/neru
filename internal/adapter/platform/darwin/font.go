//go:build darwin

package darwin

import (
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/fontcache"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/fontgeneric"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

const (
	// defaultDarwinSans is the macOS sans family, used for empty input and the
	// "Sans" and "Sans Serif" aliases.
	defaultDarwinSans = "Helvetica Neue"
	// defaultDarwinMono is the macOS baseline monospace family.
	defaultDarwinMono = "Menlo"
	// defaultDarwinSerif is the macOS baseline serif family.
	defaultDarwinSerif = "Times New Roman"
)

// darwinFamilies is what the generic aliases mean on macOS.
var darwinFamilies = fontgeneric.Families{
	Sans:  defaultDarwinSans,
	Serif: defaultDarwinSerif,
	Mono:  defaultDarwinMono,
}

// NewFontResolver returns a macOS ports.FontResolver. Generic aliases map to
// macOS families (platform/fontgeneric). Named families pass through trimmed,
// and the Objective-C layer resolves them via NSFontManager.
func NewFontResolver() ports.FontResolver {
	return &nsFontResolver{cache: fontcache.New(darwinFamilies.Resolve)}
}

// nsFontResolver implements ports.FontResolver for macOS.
type nsFontResolver struct {
	cache *fontcache.Resolver
}

// Resolve implements ports.FontResolver.
func (r *nsFontResolver) Resolve(family string) string {
	return r.cache.Resolve(family)
}
