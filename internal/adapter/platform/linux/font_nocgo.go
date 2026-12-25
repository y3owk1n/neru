//go:build linux && !cgo

package linux

import "github.com/y3owk1n/neru/v2/internal/ports"

// NewFontResolver returns a ports.FontResolver without fontconfig. It maps
// generic aliases to the Linux baselines and passes other names through.
// Cairo substitutes missing families at draw time. Cgo builds use font_cgo.go.
func NewFontResolver() ports.FontResolver {
	return &passthroughResolver{}
}

// passthroughResolver maps generic aliases and passes other names through.
type passthroughResolver struct{}

// Resolve implements ports.FontResolver.
func (passthroughResolver) Resolve(family string) string {
	return linuxFamilies.Resolve(family)
}
