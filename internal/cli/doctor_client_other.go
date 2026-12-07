//go:build !windows

package cli

import (
	"errors"

	"github.com/spf13/cobra"
)

// stoppedDaemonFailsDoctor is whether `neru doctor` fails while the daemon is
// stopped. True here, with no client-side probes to fall back on.
const stoppedDaemonFailsDoctor = true

// errDaemonNotRunning is returned when the daemon socket is missing.
var errDaemonNotRunning = errors.New("daemon not running")

func printClientDoctorWithoutDaemon(cmd *cobra.Command) error {
	cmd.Println()
	cmd.Println("The neru daemon does not appear to be running.")
	cmd.Println("Start it with: neru launch")

	return &silentError{err: errDaemonNotRunning}
}
