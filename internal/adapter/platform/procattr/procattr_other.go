//go:build !windows

package procattr

import "os/exec"

// HideConsole is a no-op outside Windows.
func HideConsole(command *exec.Cmd) {}
