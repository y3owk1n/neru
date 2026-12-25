package cli

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// errDaemonNotRunning fails the doctor when no daemon answers.
var errDaemonNotRunning = errors.New("daemon not running")

// printClientDoctorWithoutDaemon prints what this platform declares, then
// fails. It builds no system port, since on Linux that installs the GNOME
// extension or loads a KWin script, which a diagnostic must not do.
func printClientDoctorWithoutDaemon(cmd *cobra.Command) error {
	profile := platform.CurrentProfile()

	cmd.Println()
	cmd.Println("Daemon not running. Showing what this platform declares.")

	caps, known := declaredCapabilities(profile.OS)
	if known {
		cmd.Println()
		cmd.Println("Platform capabilities:")
		printCapabilityLine(cmd, "platform", caps.Platform, "")

		// Iterate the registry so the list stays complete.
		for _, entry := range caps.Entries() {
			printCapabilityLine(cmd, string(entry.Key), string(entry.Status), entry.Detail)
		}
	}

	cmd.Println()
	cmd.Printf("  Primary:  %s\n", profile.PrimaryModifier)
	cmd.Printf("  Display:  %s\n", profile.DisplayServer)
	cmd.Println()
	cmd.Println("Start the daemon with: neru launch")

	return &silentError{err: errDaemonNotRunning}
}

// declaredCapabilities is the capability preset for os. The daemon reports the
// live matrix, which can differ (e.g. per Linux compositor).
func declaredCapabilities(os platform.OS) (ports.PlatformCapabilities, bool) {
	switch os {
	case platform.Darwin:
		return ports.DarwinCapabilities(), true
	case platform.Linux:
		return ports.LinuxCapabilities(), true
	case platform.Windows:
		return ports.WindowsCapabilities(), true
	case platform.Unknown:
	}

	return ports.PlatformCapabilities{}, false
}

func printCapabilityLine(cmd *cobra.Command, name, status, detail string) {
	if detail != "" {
		cmd.Printf("  %-22s %s (%s)\n", name+":", status, detail)

		return
	}

	cmd.Printf("  %-22s %s\n", name+":", status)
}
