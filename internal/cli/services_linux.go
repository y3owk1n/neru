//go:build linux

package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/y3owk1n/neru/v2/internal/buildinfo"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// Linux service management is a systemd user unit only, ordered against the
// graphical session. Other init systems get an error naming systemd
// (docs/adr/0013-parity-is-measured-in-words-not-subsystems.md).
const (
	// serviceUnitName is plain, since users type it into `systemctl --user`.
	serviceUnitName = "neru.service"

	// systemdRuntimeMarker is what sd_booted(3) checks. `systemctl` on PATH
	// proves nothing.
	systemdRuntimeMarker = "/run/systemd/system"

	// linuxServicesDocs is the docs page for when services can't help.
	linuxServicesDocs = "docs/guide/linux.md#systemd-user-service"

	unitDirPerm  = 0o755
	unitFilePerm = 0o644
)

// systemctlTimeout bounds every user manager call. Sized for `daemon-reload`
// on a busy machine. Nothing waits on the Type=simple daemon starting.
const systemctlTimeout = 15 * time.Second

// unitEnabled and unitDisabled are the is-enabled states start and stop leave.
const (
	unitEnabled  = "enabled"
	unitDisabled = "disabled"
)

// serviceUnitMarker is written into each unit Neru installs. Hand-written
// units use the same path, and the marker tells them apart.
const serviceUnitMarker = "# Installed by `neru services install`"

// serviceUnitTemplate is the systemd user unit Neru installs. It binds to
// graphical-session.target because starting before a display server makes it
// crash loop. After=, WantedBy= and PartOf= let it survive logging out and
// back in.
const serviceUnitTemplate = serviceUnitMarker + `
# Neru rewrites this file on install and deletes it on uninstall. A neru.service
# without the line above is one Neru leaves alone.

[Unit]
Description=Neru keyboard-driven mouse replacement daemon
Documentation=https://github.com/y3owk1n/neru
After=graphical-session.target
PartOf=graphical-session.target

[Service]
Type=simple
ExecStart=NERU_BINARY_PATH launch
Restart=on-failure
RestartSec=5

[Install]
WantedBy=graphical-session.target
`

// renderServiceUnit fills the unit template with the binary's absolute path.
func renderServiceUnit(binaryPath string) string {
	return strings.ReplaceAll(
		serviceUnitTemplate,
		"NERU_BINARY_PATH",
		systemdQuoteExecPath(binaryPath),
	)
}

// systemdQuoteExecPath quotes a path for an Exec line. It's double-quoted,
// backslashes and quotes are escaped, and % becomes %% (specifiers expand
// even inside quotes).
func systemdQuoteExecPath(path string) string {
	escaped := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		`%`, `%%`,
	).Replace(path)

	return `"` + escaped + `"`
}

// systemdIsInit reports whether systemd booted this machine, by its runtime
// marker directory.
func systemdIsInit(markerDir string) bool {
	info, err := os.Stat(markerDir)

	return err == nil && info.IsDir()
}

// errNotSystemd is the error every subcommand returns when systemd isn't
// init.
func errNotSystemd(action string) error {
	return derrors.Newf(
		derrors.CodeNotSupported,
		"services %s manages a systemd user unit, and this machine was not booted "+
			"by systemd. Other init systems (runit, OpenRC, s6) are not supported. "+
			"Start `neru launch` from your session or supervisor instead, see %s",
		action,
		buildinfo.DocsURL(linuxServicesDocs, buildinfo.Version),
	)
}

// requireSystemd is the first check in every subcommand.
func requireSystemd(action string) error {
	if !systemdIsInit(systemdRuntimeMarker) {
		return errNotSystemd(action)
	}

	return nil
}

// serviceUnitPath returns the unit path under the XDG config home, beside a
// relocated config.
func serviceUnitPath() (string, error) {
	configHome, err := xdgConfigHome()
	if err != nil {
		return "", err
	}

	return filepath.Join(configHome, "systemd", "user", serviceUnitName), nil
}

// xdgConfigHome resolves $XDG_CONFIG_HOME per the Base Directory spec. Only an
// absolute value counts. The default is ~/.config.
func xdgConfigHome() (string, error) {
	if dir := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(dir) {
		return dir, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(home, ".config"), nil
}

// getBinaryPath resolves the running binary to a real path, since the unit
// outlives any PATH or symlink used at install.
func getBinaryPath() (string, error) {
	execPath, err := os.Executable()
	if err != nil {
		return "", derrors.Wrap(err, derrors.CodeConfigIOFailed, "failed to locate the neru binary")
	}

	resolved, err := filepath.EvalSymlinks(execPath)
	if err != nil {
		return "", derrors.Wrap(
			err,
			derrors.CodeConfigIOFailed,
			"failed to resolve the neru binary path",
		)
	}

	return resolved, nil
}

// systemctl runs a `systemctl --user` subcommand and returns its combined
// output, so a failure can quote systemd.
func systemctl(args ...string) (string, error) {
	// A dead user manager (often a stale DBUS_SESSION_BUS_ADDRESS over SSH)
	// hangs systemctl, and `status` must still return.
	ctx, cancel := context.WithTimeout(context.Background(), systemctlTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "systemctl", append([]string{"--user"}, args...)...)

	output, err := cmd.CombinedOutput()

	return strings.TrimSpace(string(output)), err
}

// runSystemctl is like systemctl but returns only an error, with the output in
// it. attempt finishes the message "failed to ...", so pass a verb phrase.
func runSystemctl(attempt string, args ...string) error {
	output, err := systemctl(args...)
	if err == nil {
		return nil
	}

	if output == "" {
		return derrors.Wrapf(err, derrors.CodeExecFailed, "failed to %s", attempt)
	}

	return derrors.Wrapf(err, derrors.CodeExecFailed, "failed to %s: %s", attempt, output)
}

// serviceUnitExists reports whether any neru.service user unit exists, Neru's
// or a package manager's (`systemctl --user cat`). The file check goes first,
// since `cat` fails with no user manager.
func serviceUnitExists(unitPath string) bool {
	_, statErr := os.Stat(unitPath)
	if statErr == nil {
		return true
	}

	_, catErr := systemctl("cat", serviceUnitName)

	return catErr == nil
}

func installService() error {
	err := requireSystemd("install")
	if err != nil {
		return err
	}

	unitPath, err := serviceUnitPath()
	if err != nil {
		return err
	}

	if serviceUnitExists(unitPath) {
		return derrors.Newf(
			derrors.CodeInvalidInput,
			"a %s user unit already exists (Neru's own lives at %s). "+
				"Uninstall it, or the package manager installation that provides it "+
				"(such as nix or home-manager), before installing again",
			serviceUnitName,
			unitPath,
		)
	}

	err = requireScannedUnitDir(filepath.Dir(unitPath))
	if err != nil {
		return err
	}

	binPath, err := getBinaryPath()
	if err != nil {
		return err
	}

	err = os.MkdirAll(filepath.Dir(unitPath), unitDirPerm)
	if err != nil {
		return derrors.Wrap(
			err,
			derrors.CodeConfigIOFailed,
			"failed to create the systemd user unit directory",
		)
	}

	err = os.WriteFile(unitPath, []byte(renderServiceUnit(binPath)), unitFilePerm)
	if err != nil {
		return derrors.Wrap(
			err,
			derrors.CodeConfigIOFailed,
			"failed to write the systemd user unit",
		)
	}

	// A rejected unit would block the next install, so remove it and reload.
	err = enableService()
	if err != nil {
		_ = os.Remove(unitPath)
		_, _ = systemctl("daemon-reload")

		return err
	}

	return nil
}

// requireScannedUnitDir refuses to install where the user manager won't look.
// Its search path is fixed at session start, so a later $XDG_CONFIG_HOME
// would make `enable` report a missing unit. An unreachable manager is left
// for `enable` to report.
func requireScannedUnitDir(unitDir string) error {
	searchPath, err := systemctl("show", "--property=UnitPath", "--value")
	if err != nil {
		return nil //nolint:nilerr // no manager to ask; enable is what reports it
	}

	if unitDirIsScanned(unitDir, searchPath) {
		return nil
	}

	return derrors.Newf(
		derrors.CodeInvalidInput,
		"systemd's user manager does not scan %s, so a unit written there would never "+
			"load. Its search path was fixed when your session started, and "+
			"$XDG_CONFIG_HOME is %q in this shell. Unset it here, or export it in your "+
			"session and run `systemctl --user import-environment XDG_CONFIG_HOME` "+
			"followed by `systemctl --user daemon-reexec`",
		unitDir,
		os.Getenv("XDG_CONFIG_HOME"),
	)
}

// unitDirIsScanned reports whether dir is in `systemctl show -p UnitPath`, an
// unescaped space-separated list. A dir with a space reads as yes, since
// refusing a working install is worse.
func unitDirIsScanned(unitDir, searchPath string) bool {
	cleaned := filepath.Clean(unitDir)
	if slices.Contains(strings.Fields(searchPath), cleaned) {
		return true
	}

	return strings.Contains(cleaned, " ") && strings.Contains(searchPath, cleaned)
}

// requireOwnUnit stops `uninstall` from removing a neru.service Neru didn't
// write (a nix or home-manager symlink, a distro unit, a hand-written file),
// judged by the marker line. knownToSystemd tells "nothing installed" (no-op)
// from "installed elsewhere" (refuse).
func requireOwnUnit(unitPath string, knownToSystemd bool) error {
	info, err := os.Lstat(unitPath)
	if err != nil {
		if knownToSystemd {
			return derrors.Newf(
				derrors.CodeInvalidInput,
				"a %s user unit exists, but not at %s, so Neru did not install it. "+
					"Remove it through whatever put it on systemd's search path "+
					"(a distribution package, nix, or home-manager)",
				serviceUnitName,
				unitPath,
			)
		}

		return nil
	}

	if info.Mode()&os.ModeSymlink != 0 {
		return derrors.Newf(
			derrors.CodeInvalidInput,
			"%s is a symlink, so Neru did not write it. A package manager such as "+
				"nix or home-manager did, so disable the service there instead",
			unitPath,
		)
	}

	contents, err := os.ReadFile(unitPath)
	if err != nil {
		return derrors.Wrapf(
			err,
			derrors.CodeConfigIOFailed,
			"failed to read the systemd user unit at %s to check whether Neru wrote it",
			unitPath,
		)
	}

	if !strings.Contains(string(contents), serviceUnitMarker) {
		return derrors.Newf(
			derrors.CodeInvalidInput,
			"%s carries no %q line, so Neru did not write it. A hand-written unit or "+
				"a configuration tool did. Remove it there, and `neru services install` "+
				"will write Neru's own in its place",
			unitPath,
			serviceUnitMarker,
		)
	}

	return nil
}

// enableService reloads systemd, then runs enable --now so the unit starts
// now and at every login.
func enableService() error {
	err := runSystemctl("reload the systemd user manager", "daemon-reload")
	if err != nil {
		return err
	}

	return runSystemctl("enable the service", "enable", "--now", serviceUnitName)
}

func uninstallService() error {
	err := requireSystemd("uninstall")
	if err != nil {
		return err
	}

	unitPath, err := serviceUnitPath()
	if err != nil {
		return err
	}

	installed := serviceUnitExists(unitPath)

	err = requireOwnUnit(unitPath, installed)
	if err != nil {
		return err
	}

	// Nothing installed is a no-op. Don't ask systemd, which would error.
	if !installed {
		return nil
	}

	// `disable --now` is idempotent, so any failure here is real.
	err = runSystemctl(
		"stop and disable the service (the unit file at "+unitPath+" was left in place)",
		"disable", "--now", serviceUnitName,
	)
	if err != nil {
		return err
	}

	err = os.Remove(unitPath)
	if err != nil && !os.IsNotExist(err) {
		return derrors.Wrap(
			err,
			derrors.CodeConfigIOFailed,
			"failed to remove the systemd user unit",
		)
	}

	return runSystemctl(
		"reload the systemd user manager after removing "+unitPath+
			" (run `systemctl --user daemon-reload` once it is reachable)",
		"daemon-reload",
	)
}

// requireOwnServiceUnit is the first check in start, stop and restart. They
// refuse when no unit is installed, and like uninstall they skip a unit Neru
// didn't write, since disabling a nix or home-manager unit removes its link.
func requireOwnServiceUnit(action string) error {
	err := requireSystemd(action)
	if err != nil {
		return err
	}

	unitPath, err := serviceUnitPath()
	if err != nil {
		return err
	}

	if !serviceUnitExists(unitPath) {
		return derrors.Newf(
			derrors.CodeInvalidInput,
			"services %s: no unit at %s, run `neru services install` first",
			action,
			unitPath,
		)
	}

	err = requireOwnUnit(unitPath, true)
	if err != nil {
		return err
	}

	return requireManagerResolves(unitPath)
}

// requireManagerResolves refuses when the user manager resolves neru.service
// to a different file than unitPath (e.g. a later $XDG_CONFIG_HOME). An
// unreachable manager is left to the next systemctl call.
func requireManagerResolves(unitPath string) error {
	fragment, err := systemctl("show", "--property=FragmentPath", "--value", serviceUnitName)
	if err != nil || fragment == "" || filepath.Clean(fragment) == filepath.Clean(unitPath) {
		return nil //nolint:nilerr // the systemctl call that follows reports it
	}

	return derrors.Newf(
		derrors.CodeInvalidInput,
		"systemd's user manager loads %s from %s, not from %s where Neru checked it. "+
			"Manage that unit with the tool that installed it, or unset $XDG_CONFIG_HOME "+
			"in this shell if it differs from your session's",
		serviceUnitName,
		fragment,
		unitPath,
	)
}

// startService undoes stopService. It enables the unit and starts it now.
func startService() error {
	err := requireOwnServiceUnit("start")
	if err != nil {
		return err
	}

	return runSystemctl("enable and start the service", "enable", "--now", serviceUnitName)
}

// stopService stops and disables the unit until startService. The unit file
// stays.
func stopService() error {
	err := requireOwnServiceUnit("stop")
	if err != nil {
		return err
	}

	return runSystemctl("stop and disable the service", "disable", "--now", serviceUnitName)
}

// restartService refuses a unit stopService disabled, which would run the
// daemon while it stays off at login.
func restartService() error {
	err := requireOwnServiceUnit("restart")
	if err != nil {
		return err
	}

	if systemctlWord("is-enabled") == unitDisabled {
		return derrors.New(
			derrors.CodeInvalidInput,
			"the service is stopped, run `neru services start` to start it",
		)
	}

	return runSystemctl("restart the service", "restart", serviceUnitName)
}

// serviceUnitState is what `neru services status` reports, kept apart from
// the wording so it tests without systemd.
type serviceUnitState struct {
	// systemdBooted is false on a machine running another init.
	systemdBooted bool
	// installed is whether any neru.service user unit exists.
	installed bool
	// unitPath is where Neru writes its unit.
	unitPath string
	// active and enabled are systemctl's words, to match
	// `systemctl --user status`.
	active  string
	enabled string
}

// describeServiceStatus renders state as one line. A missing unit or a missing
// systemd still gets a normal line. The non-systemd line has the docs link the
// other subcommands put in their CodeNotSupported.
func describeServiceStatus(state serviceUnitState, docsURL string) string {
	if !state.systemdBooted {
		return "Service management requires systemd. This machine was not " +
			"booted by systemd, so there is no user unit to report on. See " +
			docsURL
	}

	if !state.installed {
		return "Service not installed: no unit at " + state.unitPath +
			". Run `neru services install` to create it"
	}

	return "Service installed: " + activeWord(state.active) + ", " + state.enabled + " at login"
}

// activeWord says running or stopped like macOS and Windows, and passes other
// systemctl words such as failed through.
func activeWord(active string) string {
	switch active {
	case "active":
		return "running"
	case "inactive":
		return "stopped"
	default:
		return active
	}
}

func statusService() serviceStatus {
	docsURL := buildinfo.DocsURL(linuxServicesDocs, buildinfo.Version)

	unitPath, err := serviceUnitPath()
	if err != nil {
		return serviceStatus{
			Message: "Service status unavailable: " + err.Error(),
			Error:   err.Error(),
		}
	}

	state := serviceUnitState{
		systemdBooted: systemdIsInit(systemdRuntimeMarker),
		unitPath:      unitPath,
	}

	if !state.systemdBooted {
		return reportServiceStatus(state, docsURL)
	}

	state.installed = serviceUnitExists(unitPath)
	if !state.installed {
		return reportServiceStatus(state, docsURL)
	}

	state.active = systemctlWord("is-active")
	state.enabled = systemctlWord("is-enabled")

	return reportServiceStatus(state, docsURL)
}

// reportServiceStatus converts state for `neru services status`.
func reportServiceStatus(state serviceUnitState, docsURL string) serviceStatus {
	status := serviceStatus{
		Supported:     state.systemdBooted,
		Installed:     state.installed,
		Running:       state.active == "active",
		StartsAtLogin: state.enabled == unitEnabled,
		Message:       describeServiceStatus(state, docsURL),
	}

	if state.installed {
		for _, word := range []string{state.active, state.enabled} {
			if !systemctlAnswered(word) {
				status.Error = "systemctl could not read the unit: " + word

				break
			}
		}
	}

	return status
}

// systemctlNoAnswer is what systemctlWord returns when systemctl printed
// nothing (e.g. a timeout).
const systemctlNoAnswer = "unknown"

// systemctlWord runs a one-word query such as is-active or is-enabled. Both
// exit non-zero for normal results ("inactive", "disabled"). stdout is the
// result and the exit status is ignored.
func systemctlWord(query string) string {
	output, _ := systemctl(query, serviceUnitName)
	if output == "" {
		return systemctlNoAnswer
	}

	return output
}

// systemctlAnswered reports whether word came from systemd. Its replies are one
// word. A failed read prints a sentence ("Failed to connect to bus") or
// nothing.
func systemctlAnswered(word string) bool {
	return word != systemctlNoAnswer && !strings.ContainsAny(word, " \t\n")
}
