package config

import (
	"path/filepath"
	"runtime"
	"slices"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/parity"
)

// The shells general.shell starts with. Windows names cmd.exe by its usual
// path, since a table cannot read %SystemRoot%. An install on another volume
// sets the windows entry.
const (
	defaultUnixShell     = "/bin/bash"
	defaultUnixShellFlag = "-lc"
	defaultWindowsShell  = `C:\Windows\System32\cmd.exe`
	defaultWindowsFlag   = "/c"
	minShellCommandParts = 2
)

func defaultShell() PerPlatform[[]string] {
	return PerPlatform[[]string]{
		Darwin:  []string{defaultUnixShell, defaultUnixShellFlag},
		Linux:   []string{defaultUnixShell, defaultUnixShellFlag},
		Windows: []string{defaultWindowsShell, defaultWindowsFlag},
	}
}

// ShellCommand returns the command an exec step runs on goos, before the step's
// command string is appended.
func (g GeneralConfig) ShellCommand(goos string) []string {
	return slices.Clone(g.Shell.ForOS(goos))
}

// validateShell refuses a shell command that cannot run an exec step. Every
// entry needs an argument. Only the running platform's entry needs an absolute
// path, so one value such as ["/bin/zsh", "-lc"] loads on macOS and Linux, and
// Windows refuses it.
func (g GeneralConfig) validateShell() error {
	// The entry this machine reads: its GOOS, or linux for every platform
	// that is neither darwin nor windows.
	running := parity.Platform(runtime.GOOS)
	if running != parity.Darwin && running != parity.Windows {
		running = parity.Linux
	}

	for _, entry := range g.Shell.entries() {
		if len(entry.value) < minShellCommandParts {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"general.shell.%s needs the shell and at least one argument, "+
					"since Neru appends the step's command string last",
				entry.platform,
			)
		}

		if entry.platform == running && !filepath.IsAbs(entry.value[0]) {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"general.shell.%s must start with an absolute path (got: %q)",
				entry.platform,
				entry.value[0],
			)
		}
	}

	return nil
}
