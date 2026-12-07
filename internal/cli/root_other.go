//go:build !darwin && !windows

package cli

// isRunningFromAppBundle is always false off macOS and Windows.
func isRunningFromAppBundle() bool {
	return false
}
