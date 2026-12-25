//go:build darwin

package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/y3owk1n/neru/v2/internal/adapter/logger"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

const (
	serviceLabel    = "com.y3owk1n.neru"
	launchAgentsDir = "~/Library/LaunchAgents"
	plistFile       = launchAgentsDir + "/" + serviceLabel + ".plist"
)

// daemonStderrFileName is where the login agent's stderr goes, in the
// per-user log directory. Stderr catches panics, native crashes and early
// startup failures. Stdout isn't redirected, since it only duplicates app.log.
const daemonStderrFileName = "daemon.err.log"

const plistTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>com.y3owk1n.neru</string>
    <key>ProgramArguments</key>
    <array>
        <string>NERU_BINARY_PATH</string>
        <string>launch</string>
    </array>
    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <dict>
        <key>SuccessfulExit</key>
        <false/>
    </dict>
    <key>StandardErrorPath</key>
    <string>NERU_STDERR_PATH</string>
    <key>ProcessType</key>
    <string>Interactive</string>
    <key>LimitLoadToSessionType</key>
    <string>Aqua</string>
    <key>Nice</key>
    <integer>-10</integer>
    <key>ThrottleInterval</key>
    <integer>10</integer>
    <key>EnvironmentVariables</key>
    <dict>
        <key>PATH</key>
        <string>/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin</string>
    </dict>
</dict>
</plist>`

var (
	errServiceAlreadyLoaded = errors.New(
		"service is already loaded, check for existing installations (e.g., nix-darwin, home-manager) and uninstall them first",
	)
	errPlistAlreadyExists  = errors.New("plist file already exists")
	errServiceNotInstalled = derrors.New(
		derrors.CodeInvalidInput,
		"no service is installed, run `neru services install` first",
	)
	errServiceStopped = derrors.New(
		derrors.CodeInvalidInput,
		"the service is stopped, run `neru services start` to start it",
	)
)

// serviceDomain is the per-user launchd domain the agent loads into.
func serviceDomain() string {
	return "gui/" + strconv.Itoa(os.Getuid())
}

// serviceTarget is the agent's name in the form that enable, disable, bootout
// and kickstart take.
func serviceTarget() string {
	return serviceDomain() + "/" + serviceLabel
}

// launchctl runs a launchctl subcommand and puts its output in the error.
func launchctl(args ...string) error {
	_, err := launchctlOutput(args...)

	return err
}

// launchctlOutput is like launchctl but also returns the output.
func launchctlOutput(args ...string) (string, error) {
	output, err := exec.CommandContext(context.Background(), "launchctl", args...).
		CombinedOutput()
	if err != nil {
		return "", derrors.Wrapf(
			err,
			derrors.CodeExecFailed,
			"launchctl %s: %s",
			args[0],
			strings.TrimSpace(string(output)),
		)
	}

	return string(output), nil
}

// plistPath returns the agent's expanded plist path.
func plistPath() (string, error) {
	path, err := expandPath(plistFile)
	if err != nil {
		return "", fmt.Errorf("failed to expand plist path: %w", err)
	}

	return path, nil
}

// plistInstalled reports whether anything is at the plist path, to tell a
// stopped service from one never installed.
func plistInstalled(path string) bool {
	_, err := os.Lstat(path)

	return err == nil
}

// daemonStderrPath returns the absolute path for the agent's stderr. launchd
// doesn't expand "~", so the home directory is resolved here.
func daemonStderrPath() (string, error) {
	logDir, err := logger.DefaultLogDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(logDir, daemonStderrFileName), nil
}

// plistTextEscaper escapes XML text for a plist <string>. A path like "A&B"
// would otherwise make a plist launchctl refuses to load.
var plistTextEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// renderPlist fills the agent template with the binary path and the stderr
// file path.
func renderPlist(binPath, stderrPath string) string {
	return strings.NewReplacer(
		"NERU_BINARY_PATH", plistTextEscaper.Replace(binPath),
		"NERU_STDERR_PATH", plistTextEscaper.Replace(stderrPath),
	).Replace(plistTemplate)
}

func getBinaryPath() (string, error) {
	execPath, err := os.Executable()
	if err != nil {
		return "", err
	}

	return filepath.EvalSymlinks(execPath)
}

// isServiceLoaded checks the gui domain. A plain launchctl list reports on the
// caller's session, which over SSH isn't the agent's session.
func isServiceLoaded() bool {
	return launchctl("print", serviceTarget()) == nil
}

func installService() error {
	if isServiceLoaded() {
		return errServiceAlreadyLoaded
	}

	binPath, err := getBinaryPath()
	if err != nil {
		return fmt.Errorf("failed to get binary path: %w", err)
	}

	// launchd creates the stderr file but not its directory, so make it before
	// bootstrap or the first launch's stderr is lost.
	stderrPath, err := daemonStderrPath()
	if err != nil {
		return fmt.Errorf("failed to resolve the log directory: %w", err)
	}

	err = os.MkdirAll(filepath.Dir(stderrPath), logger.DefaultDirPerms)
	if err != nil {
		return fmt.Errorf("failed to create the log directory: %w", err)
	}

	plistContent := renderPlist(binPath, stderrPath)

	expandedDir, err := expandPath(launchAgentsDir)
	if err != nil {
		return fmt.Errorf("failed to expand LaunchAgents path: %w", err)
	}

	expandedPlist := filepath.Join(expandedDir, serviceLabel+".plist")

	_, statErr := os.Stat(expandedPlist)
	if statErr == nil {
		return fmt.Errorf(
			"%w at %s, remove it manually or uninstall first",
			errPlistAlreadyExists,
			expandedPlist,
		)
	}

	const dirPerm = 0o755

	err = os.MkdirAll(expandedDir, dirPerm)
	if err != nil {
		return fmt.Errorf("failed to create LaunchAgents directory: %w", err)
	}

	const filePerm = 0o644

	err = os.WriteFile(expandedPlist, []byte(plistContent), filePerm)
	if err != nil {
		return fmt.Errorf("failed to write plist: %w", err)
	}

	// launchd refuses to load an agent that `neru services stop` disabled.
	err = launchctl("enable", serviceTarget())
	if err != nil {
		return errors.Join(
			fmt.Errorf("failed to enable service: %w", err),
			os.Remove(expandedPlist),
		)
	}

	// A plist launchd rejected would block the next install, so remove it.
	err = launchctl("bootstrap", serviceDomain(), expandedPlist)
	if err != nil {
		return errors.Join(fmt.Errorf("failed to load service: %w", err), os.Remove(expandedPlist))
	}

	return nil
}

func uninstallService() error {
	expandedPlist, err := plistPath()
	if err != nil {
		return err
	}

	_ = launchctl("bootout", serviceTarget()) // Ignore error if not loaded

	// Clear a stop's disable, or a later plist with this label won't load.
	_ = launchctl("enable", serviceTarget())

	err = os.Remove(expandedPlist)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove plist: %w", err)
	}

	return nil
}

// startService undoes stopService. It enables the agent for login, then loads
// the plist (RunAtLoad starts neru) or kickstarts an already loaded agent.
func startService() error {
	path, err := plistPath()
	if err != nil {
		return err
	}

	loaded := isServiceLoaded()
	if !loaded && !plistInstalled(path) {
		return errServiceNotInstalled
	}

	err = launchctl("enable", serviceTarget())
	if err != nil {
		return fmt.Errorf("failed to enable service: %w", err)
	}

	if loaded {
		err = launchctl("kickstart", serviceTarget())
		if err != nil {
			return fmt.Errorf("failed to start service: %w", err)
		}

		return nil
	}

	err = launchctl("bootstrap", serviceDomain(), path)
	if err != nil {
		return fmt.Errorf("failed to load service: %w", err)
	}

	return nil
}

// stopService stops the agent until startService, across logins. It disables
// the agent and unloads it. The plist stays.
func stopService() error {
	path, err := plistPath()
	if err != nil {
		return err
	}

	loaded := isServiceLoaded()
	if !loaded && !plistInstalled(path) {
		return errServiceNotInstalled
	}

	err = launchctl("disable", serviceTarget())
	if err != nil {
		return fmt.Errorf("failed to disable service: %w", err)
	}

	if !loaded {
		return nil
	}

	err = launchctl("bootout", serviceTarget())
	if err != nil {
		return fmt.Errorf("failed to unload service: %w", err)
	}

	return nil
}

// restartService restarts the loaded agent with kickstart -k.
func restartService() error {
	if !isServiceLoaded() {
		path, err := plistPath()
		if err == nil && plistInstalled(path) {
			return errServiceStopped
		}

		return errServiceNotInstalled
	}

	err := launchctl("kickstart", "-k", serviceTarget())
	if err != nil {
		return fmt.Errorf("failed to restart service: %w", err)
	}

	return nil
}

// statusService reads the agent's state from launchd.
func statusService() serviceStatus {
	path, err := plistPath()
	installed := err == nil && plistInstalled(path)

	// If launchd can't read the domain, fail here so a script doesn't read it
	// as a missing agent.
	disabled, err := launchctlOutput("print-disabled", serviceDomain())
	startsAtLogin := installed && err == nil && !launchdDisabled(disabled)

	readErr := ""
	if err != nil {
		readErr = err.Error()
	}

	state := launchdState{installed: installed, startsAtLogin: startsAtLogin, plistPath: path}

	printed, err := launchctlOutput("print", serviceTarget())
	if err == nil {
		state.loaded = true
		state.running = launchdRunning(printed)
	}

	return serviceStatus{
		Supported:     true,
		Installed:     state.installed || state.loaded,
		Running:       state.running,
		StartsAtLogin: state.startsAtLogin,
		Message:       describeServiceStatus(state),
		Error:         readErr,
	}
}

// launchdState is what `neru services status` reports, kept apart from the
// wording so it tests without launchd.
type launchdState struct {
	installed, loaded, running, startsAtLogin bool
	plistPath                                 string
}

// describeServiceStatus renders state as one line, worded like Linux and
// Windows.
func describeServiceStatus(state launchdState) string {
	if !state.installed && !state.loaded {
		return "Service not installed: no plist at " + state.plistPath +
			". Run `neru services install` to create it"
	}

	running := "stopped"
	if state.running {
		running = "running"
	} else if state.loaded {
		running = "loaded (not running)"
	}

	atLogin := "disabled"
	if state.startsAtLogin {
		atLogin = "enabled"
	}

	return "Service installed: " + running + ", " + atLogin + " at login"
}

// launchdDisabled reads the agent's entry from `launchctl print-disabled`.
// Older macOS writes true, newer writes disabled.
func launchdDisabled(printed string) bool {
	for line := range strings.SplitSeq(printed, "\n") {
		label, value, found := strings.Cut(strings.TrimSpace(line), " => ")
		if found && label == strconv.Quote(serviceLabel) {
			return value == "disabled" || value == "true"
		}
	}

	return false
}

// launchdRunning reads the agent's state from `launchctl print`. The agent's
// own properties are indented one tab, nested blocks further.
func launchdRunning(printed string) bool {
	for line := range strings.SplitSeq(printed, "\n") {
		if line == "\tstate = running" {
			return true
		}
	}

	return false
}

func expandPath(path string) (string, error) {
	if strings.HasPrefix(path, "~") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}

		return filepath.Join(home, path[1:]), nil
	}

	return path, nil
}
