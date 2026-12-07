//go:build windows

package main

import "github.com/spf13/cobra"

func init() {
	// Turn off cobra's Explorer double-click notice. isRunningFromAppBundle
	// launches the daemon in that case.
	cobra.MousetrapHelpText = ""
}
