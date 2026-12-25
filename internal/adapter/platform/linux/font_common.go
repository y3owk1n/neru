//go:build linux

package linux

import "github.com/y3owk1n/neru/v2/internal/adapter/platform/fontgeneric"

const (
	// defaultLinuxSans is the baseline Linux sans-serif family, used when
	// fontconfig is absent or the family is missing.
	defaultLinuxSans = "DejaVu Sans"
	// defaultLinuxMono is the baseline Linux monospace family.
	defaultLinuxMono = "DejaVu Sans Mono"
	// defaultLinuxSerif is the baseline Linux serif family.
	defaultLinuxSerif = "DejaVu Serif"
)

// linuxFamilies are the Linux families for the generic aliases.
var linuxFamilies = fontgeneric.Families{
	Sans:  defaultLinuxSans,
	Serif: defaultLinuxSerif,
	Mono:  defaultLinuxMono,
}

// defaultForMapped returns the fallback baseline for a mapped family,
// defaulting to sans. It matches the mapped name, so "DejaVu Serif" without
// DejaVu installed still falls back to serif.
func defaultForMapped(mapped string) string {
	switch mapped {
	case defaultLinuxSerif:
		return defaultLinuxSerif
	case defaultLinuxMono:
		return defaultLinuxMono
	default:
		return defaultLinuxSans
	}
}
