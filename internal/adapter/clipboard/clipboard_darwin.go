//go:build darwin

package clipboard

import "context"

// pbcopyPath is where pbcopy lives on every macOS install.
const pbcopyPath = "/usr/bin/pbcopy"

// writeText sets the clipboard through pbcopy. pbcopy decodes input per LANG,
// which a login daemon may lack, so LANG is set to UTF-8 to keep non-ASCII
// text intact.
func writeText(ctx context.Context, text string) error {
	return runCopier(ctx, []string{pbcopyPath}, []string{"LANG=en_US.UTF-8"}, text)
}
