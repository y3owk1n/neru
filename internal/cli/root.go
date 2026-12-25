package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/buildinfo"
	"github.com/y3owk1n/neru/v2/internal/cli/cliutil"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/ipcendpoint"
)

const (
	// DefaultIPCTimeoutSeconds is the client's IPC round trip timeout. Keep it
	// well above the daemon's per-request budget (modes.HintTimeout, 5s, plus
	// activation), or the client hangs up first and the daemon logs a spurious
	// "broken pipe".
	DefaultIPCTimeoutSeconds = 10
)

var (
	configPath string
	// LaunchFunc is set by main to handle daemon launch.
	LaunchFunc func(configPath string)
	// timeoutSec is set by --timeout. Defaults to DefaultIPCTimeoutSeconds so
	// pre-parse use matches.
	timeoutSec = DefaultIPCTimeoutSeconds

	// CLI utilities.
	formatter *cliutil.OutputFormatter
)

// RootCmd is the root CLI command for Neru.
var RootCmd = &cobra.Command{
	Use:   "neru",
	Short: "Neru - Keyboard-driven navigation tool",
	Long: `Neru is a keyboard-driven navigation tool that provides
vim-like navigation capabilities across applications using accessibility APIs.

AI agents: run 'neru agent-guide' first. It describes this build.`,
	Example: `  neru launch                        Start the Neru daemon
  neru status                        Show daemon status
  neru hints --action left_click     Activate hints mode with pending click
  neru action scroll_down --steps 3  Scroll down 3 steps`,
	SilenceErrors: true,
	Version:       buildinfo.Version,
	RunE: func(cmd *cobra.Command, args []string) error {
		if IsRunningFromAppBundle() && len(args) == 0 {
			return launchProgram(cmd, configPath)
		}

		return cmd.Help()
	},
}

// silentError wraps an error already printed to stderr, so Execute doesn't
// print it again.
type silentError struct{ err error }

func (e *silentError) Error() string { return e.err.Error() }
func (e *silentError) Unwrap() error { return e.err }

// setSilenceUsage wraps every command's PersistentPreRunE to set SilenceUsage.
// It's per command because Cobra skips a root hook when a child defines its
// own.
func setSilenceUsage(cmd *cobra.Command) {
	origE := cmd.PersistentPreRunE
	origNonE := cmd.PersistentPreRun

	// Clear the non-E hook so Cobra doesn't call it twice. The wrapper calls
	// it.
	cmd.PersistentPreRun = nil

	cmd.PersistentPreRunE = func(_cmd *cobra.Command, args []string) error {
		_cmd.SilenceUsage = true
		if origE != nil {
			return origE(_cmd, args)
		}
		// Preserve a non-E hook if one was set instead.
		if origNonE != nil {
			origNonE(_cmd, args)
		}

		return nil
	}
	for _, child := range cmd.Commands() {
		setSilenceUsage(child)
	}
}

// Execute initializes and runs the CLI application.
func Execute() {
	setSilenceUsage(RootCmd)

	executeErr := RootCmd.Execute()
	if executeErr != nil {
		// If the command already printed detailed output, don't repeat it.
		if _, ok := errors.AsType[*silentError](executeErr); !ok {
			fmt.Fprintln(os.Stderr, executeErr)
		}

		os.Exit(1)
	}
}

func init() {
	// The CLI and the daemon both import this, so they agree on the IPC
	// version.
	ipc.SetBuildVersion(buildinfo.Version)

	// cmd.Println goes to stdout so output pipes. cmd.PrintErrln stays on
	// stderr.
	RootCmd.SetOut(os.Stdout)

	formatter = cliutil.NewOutputFormatter()

	RootCmd.SetVersionTemplate(
		fmt.Sprintf(
			"Neru version %s\nGit commit: %s\nBuild date: %s\n",
			buildinfo.Version,
			buildinfo.GitCommit,
			buildinfo.BuildDate,
		),
	)

	RootCmd.PersistentFlags().StringVarP(&configPath, "config", "c", "", "Path to config file")
	RootCmd.PersistentFlags().
		IntVar(&timeoutSec, "timeout", DefaultIPCTimeoutSeconds, "IPC timeout in seconds")
}

// IsRunningFromAppBundle reports whether Neru runs from a .app bundle on
// macOS or was launched by the shell on Windows. False elsewhere. See
// root_darwin.go, root_windows.go and root_other.go.
func IsRunningFromAppBundle() bool {
	return isRunningFromAppBundle()
}

// launchProgram runs the daemon in this process, or reports one already
// running. It returns, so the caller picks the exit status.
func launchProgram(cmd *cobra.Command, cfgPath string) error {
	if ipc.IsServerRunning() {
		cmd.Println("Neru is already running")

		return nil
	}

	// The ping misses a daemon still in a startup dialog. The lock does not.
	release, lockErr := ipcendpoint.AcquireInstanceLock()
	if errors.Is(lockErr, ipcendpoint.ErrAlreadyRunning) {
		cmd.Println("Neru is already running")

		return nil
	}

	if lockErr != nil {
		cmd.PrintErrln("Error:", lockErr)

		return &silentError{err: lockErr}
	}

	defer release()

	// This process is now the daemon. On Windows, free a shell-allocated
	// console so no window lingers. No-op elsewhere or under a terminal.
	detachConsoleIfOwned()

	if LaunchFunc == nil {
		cmd.PrintErrln("Error: Launch function not initialized")

		return &silentError{
			err: derrors.New(derrors.CodeInternal, "launch function not initialized"),
		}
	}

	LaunchFunc(cfgPath)

	return nil
}

// sendCommand transmits a command to the running Neru daemon via IPC.
func sendCommand(cmd *cobra.Command, action string, args []string) error {
	communicator := cliutil.NewIPCCommunicator(timeoutSec)

	return communicator.SendAndHandle(cmd, action, args)
}

// needsDaemon is the PreRunE of a command that talks to the running daemon.
func needsDaemon(_ *cobra.Command, _ []string) error {
	return requiresRunningInstance()
}

func requiresRunningInstance() error {
	if !ipc.IsServerRunning() {
		return derrors.New(
			derrors.CodeIPCServerNotRunning,
			"neru is not running. Start it first with 'neru' or 'neru launch'",
		)
	}

	return nil
}
