//go:build !darwin

package systray

import "github.com/y3owk1n/neru/v2/internal/buildinfo"

// aboutTitle labels the first menu item, which copies the version.
func aboutTitle() string {
	return "Version: " + buildinfo.Version
}
