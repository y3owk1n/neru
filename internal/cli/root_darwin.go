//go:build darwin

package cli

import (
	"os"
	"path/filepath"
	"strings"
)

// isRunningFromAppBundle reports whether the binary is inside a .app bundle,
// to auto-launch the daemon when opened from Finder.
func isRunningFromAppBundle() bool {
	execPath, err := os.Executable()
	if err != nil {
		return false
	}

	realPath, err := filepath.EvalSymlinks(execPath)
	if err != nil {
		realPath = execPath
	}

	return strings.Contains(realPath, ".app/Contents/MacOS")
}
