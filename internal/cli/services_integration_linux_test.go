//go:build integration && linux

package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// requireSystemdMachine skips unless systemd booted this machine, the only
// Linux setup `neru services` supports.
func requireSystemdMachine(t *testing.T) {
	t.Helper()

	if !systemdIsInit(systemdRuntimeMarker) {
		t.Skip("skipping: this machine was not booted by systemd")
	}
}

// requireNoExistingUnit skips when the machine already has a neru.service, so a
// test never disturbs a real installation.
func requireNoExistingUnit(t *testing.T, unitPath string) {
	t.Helper()

	if serviceUnitExists(unitPath) {
		t.Skip("skipping: this machine already has a neru.service user unit")
	}
}

// TestRenderServiceUnit_SystemdAnalyze reads stderr lines naming
// Neru's unit. `systemd-analyze verify` exits 0 on an unknown directive and
// only warns. Other lines are about system units (CPUAccounting= on GitHub's
// Ubuntu runners).
func TestRenderServiceUnit_SystemdAnalyze(t *testing.T) {
	analyze, err := exec.LookPath("systemd-analyze")
	if err != nil {
		t.Skip("skipping: systemd-analyze is not installed")
	}

	// The verifier resolves ExecStart, so point it at the test binary.
	binary, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable() error = %v", err)
	}

	unitPath := filepath.Join(t.TempDir(), serviceUnitName)

	err = os.WriteFile(unitPath, []byte(renderServiceUnit(binary)), unitFilePerm)
	if err != nil {
		t.Fatalf("WriteFile(%s) error = %v", unitPath, err)
	}

	output, err := exec.CommandContext(t.Context(), analyze, "verify", unitPath).CombinedOutput()
	if err != nil {
		t.Fatalf("systemd-analyze verify error = %v, output:\n%s", err, output)
	}

	var diagnostics []string

	for line := range strings.Lines(string(output)) {
		if strings.Contains(line, serviceUnitName) {
			diagnostics = append(diagnostics, strings.TrimSpace(line))
		}
	}

	if len(diagnostics) > 0 {
		t.Errorf(
			"systemd-analyze verify reported diagnostics:\n%s",
			strings.Join(diagnostics, "\n"),
		)
	}
}

func TestStatusService_NotInstalled(t *testing.T) {
	requireSystemdMachine(t)

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	unitPath, err := serviceUnitPath()
	if err != nil {
		t.Fatalf("serviceUnitPath() error = %v", err)
	}

	requireNoExistingUnit(t, unitPath)

	status := statusService().Message
	if !strings.Contains(status, "Service not installed") {
		t.Errorf("statusService() = %q, want it to report that nothing is installed", status)
	}

	if !strings.Contains(status, unitPath) {
		t.Errorf("statusService() = %q, want it to name %q", status, unitPath)
	}
}

func TestStartStopService_NotInstalled(t *testing.T) {
	requireSystemdMachine(t)

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	unitPath, err := serviceUnitPath()
	if err != nil {
		t.Fatalf("serviceUnitPath() error = %v", err)
	}

	requireNoExistingUnit(t, unitPath)

	for name, run := range map[string]func() error{
		"start":   startService,
		"stop":    stopService,
		"restart": restartService,
	} {
		t.Run(name, func(t *testing.T) {
			err := run()
			if !derrors.IsCode(err, derrors.CodeInvalidInput) {
				t.Fatalf("error = %v, want %v", err, derrors.CodeInvalidInput)
			}

			if !strings.Contains(err.Error(), "neru services install") {
				t.Errorf("message = %q, want it to name the next step", err.Error())
			}
		})
	}
}

// shadowSystemctl puts a fake systemctl first on PATH to simulate a broken user
// manager. It fails for failVerb (or every verb when empty) and succeeds
// silently otherwise.
func shadowSystemctl(t *testing.T, failVerb string) {
	t.Helper()

	dir := t.TempDir()

	const script = `#!/bin/sh
for arg in "$@"; do
	if [ -z "$NERU_FAKE_SYSTEMCTL_FAIL" ] || [ "$arg" = "$NERU_FAKE_SYSTEMCTL_FAIL" ]; then
		echo "fake systemctl: cannot $arg" >&2
		exit 1
	fi
done
exit 0
`

	err := os.WriteFile(filepath.Join(dir, "systemctl"), []byte(script), 0o755)
	if err != nil {
		t.Fatalf("WriteFile(systemctl) error = %v", err)
	}

	t.Setenv("NERU_FAKE_SYSTEMCTL_FAIL", failVerb)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestStopService_ForeignUnit(t *testing.T) {
	requireSystemdMachine(t)

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	unitPath, err := serviceUnitPath()
	if err != nil {
		t.Fatalf("serviceUnitPath() error = %v", err)
	}

	err = os.MkdirAll(filepath.Dir(unitPath), unitDirPerm)
	if err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}

	err = os.WriteFile(unitPath, []byte(renderServiceUnit("/usr/local/bin/neru")), unitFilePerm)
	if err != nil {
		t.Fatalf("WriteFile(%s) error = %v", unitPath, err)
	}

	dir := t.TempDir()
	callLog := filepath.Join(dir, "calls")

	const script = `#!/bin/sh
echo "$@" >> "$NERU_FAKE_SYSTEMCTL_LOG"
case " $* " in
*" show "*) echo /home/tester/.local/share/home-manager/neru.service ;;
esac
exit 0
`

	err = os.WriteFile(filepath.Join(dir, "systemctl"), []byte(script), 0o755)
	if err != nil {
		t.Fatalf("WriteFile(systemctl) error = %v", err)
	}

	t.Setenv("NERU_FAKE_SYSTEMCTL_LOG", callLog)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	err = stopService()
	if !derrors.IsCode(err, derrors.CodeInvalidInput) {
		t.Fatalf("stopService() error = %v, want %v", err, derrors.CodeInvalidInput)
	}

	calls, _ := os.ReadFile(callLog)
	if strings.Contains(string(calls), "disable") {
		t.Errorf("stopService() ran disable on a unit it refused:\n%s", calls)
	}
}

func TestUninstallService_SystemdFailure(t *testing.T) {
	requireSystemdMachine(t)

	testCases := []struct {
		name           string
		failVerb       string
		writeUnit      bool
		wantErr        bool
		wantUnitAtPath bool
	}{
		{
			name:           "disable fails, so the unit file is left where it was",
			failVerb:       "disable",
			writeUnit:      true,
			wantErr:        true,
			wantUnitAtPath: true,
		},
		{
			name:      "the reload after removal fails and is still reported",
			failVerb:  "daemon-reload",
			writeUnit: true,
			wantErr:   true,
		},
		{
			// Nothing installed. An uninstall with nothing to do stays a no-op.
			name: "no unit installed, and systemd unreachable besides",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			shadowSystemctl(t, testCase.failVerb)

			unitPath, err := serviceUnitPath()
			if err != nil {
				t.Fatalf("serviceUnitPath() error = %v", err)
			}

			if testCase.writeUnit {
				err = os.MkdirAll(filepath.Dir(unitPath), unitDirPerm)
				if err != nil {
					t.Fatalf("MkdirAll() error = %v", err)
				}

				err = os.WriteFile(
					unitPath,
					[]byte(renderServiceUnit("/usr/local/bin/neru")),
					unitFilePerm,
				)
				if err != nil {
					t.Fatalf("WriteFile(%s) error = %v", unitPath, err)
				}
			}

			gotErr := uninstallService()
			if (gotErr != nil) != testCase.wantErr {
				t.Fatalf("uninstallService() error = %v, wantErr %v", gotErr, testCase.wantErr)
			}

			_, statErr := os.Stat(unitPath)
			if gotAtPath := statErr == nil; gotAtPath != testCase.wantUnitAtPath {
				t.Errorf(
					"unit present at %s = %v, want %v",
					unitPath,
					gotAtPath,
					testCase.wantUnitAtPath,
				)
			}
		})
	}
}

// TestInstallService_Systemd installs and starts a real user
// unit.
func TestInstallService_Systemd(t *testing.T) {
	if os.Getenv("NERU_DESKTOP_TESTS") == "" {
		t.Skip("skipping machine-modifying test; run `just test-desktop` to include it")
	}

	requireSystemdMachine(t)

	// The steps below need a user manager, which this session may not reach
	// even on a systemd machine (CI runners often can't).
	_, reachErr := systemctl("list-units", "--type=service")
	if reachErr != nil {
		t.Skip("skipping: no systemd user manager is reachable from this session")
	}

	unitPath, err := serviceUnitPath()
	if err != nil {
		t.Fatalf("serviceUnitPath() error = %v", err)
	}

	requireNoExistingUnit(t, unitPath)

	t.Cleanup(func() {
		uninstallErr := uninstallService()
		if uninstallErr != nil {
			t.Errorf("uninstallService() error = %v", uninstallErr)
		}

		_, statErr := os.Stat(unitPath)
		if !os.IsNotExist(statErr) {
			t.Errorf(
				"unit file still present at %s after uninstall (stat error = %v)",
				unitPath,
				statErr,
			)
		}

		status := statusService().Message
		if !strings.Contains(status, "Service not installed") {
			t.Errorf(
				"statusService() after uninstall = %q, want it to report nothing installed",
				status,
			)
		}
	})

	err = installService()
	if err != nil {
		t.Fatalf("installService() error = %v", err)
	}

	_, statErr := os.Stat(unitPath)
	if statErr != nil {
		t.Fatalf("unit file missing at %s after install: %v", unitPath, statErr)
	}

	enabled := systemctlWord("is-enabled")
	if enabled != unitEnabled {
		t.Errorf("is-enabled = %q, want %q", enabled, unitEnabled)
	}

	status := statusService().Message
	if !strings.Contains(status, "Service installed") {
		t.Errorf("statusService() = %q, want it to report an installed unit", status)
	}

	reinstallErr := installService()
	if reinstallErr == nil {
		t.Error("installService() on top of an existing unit succeeded, want a refusal")
	}

	// The test binary exits at once, so only accepted jobs and the login
	// enablement are checked after each verb.
	err = stopService()
	if err != nil {
		t.Fatalf("stopService() error = %v", err)
	}

	if enabled := systemctlWord("is-enabled"); enabled != unitDisabled {
		t.Errorf("is-enabled after stop = %q, want %q", enabled, unitDisabled)
	}

	err = restartService()
	if !derrors.IsCode(err, derrors.CodeInvalidInput) {
		t.Errorf("restartService() on a stopped unit error = %v, want %v",
			err, derrors.CodeInvalidInput)
	}

	err = startService()
	if err != nil {
		t.Fatalf("startService() error = %v", err)
	}

	if enabled := systemctlWord("is-enabled"); enabled != unitEnabled {
		t.Errorf("is-enabled after start = %q, want %q", enabled, unitEnabled)
	}

	err = restartService()
	if err != nil {
		t.Errorf("restartService() error = %v", err)
	}
}
