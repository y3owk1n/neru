//go:build windows

package cli

// isRunningFromAppBundle reports whether the Windows shell launched Neru
// (Explorer, Start Menu, autostart Run key), so the root command auto-launches
// the daemon like a macOS .app bundle. See startedByShell.
func isRunningFromAppBundle() bool {
	return startedByShell()
}
