//go:build integration && windows

package cli

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// testTaskPath is a task name no real install uses, so the round trip never
// touches an existing \Neru task.
func testTaskPath(t *testing.T) string {
	t.Helper()

	return fmt.Sprintf(`\NeruTest-%d`, os.Getpid())
}

// requireTaskScheduler skips when the scheduler can't be reached, as in a
// locked down session.
func requireTaskScheduler(t *testing.T, path string) {
	t.Helper()

	status := statusServiceTask(path).Message
	if strings.HasPrefix(status, "Service status unavailable") {
		t.Skipf("skipping: %s", status)
	}
}

// TestServiceTask_RoundTrip uses the real scheduler. The task runs this binary
// with `launch`, and TestMain then exits at once. The test only asserts that
// Run was accepted.
func TestServiceTask_RoundTrip(t *testing.T) {
	path := testTaskPath(t)
	requireTaskScheduler(t, path)

	t.Cleanup(func() { _ = uninstallServiceTask(path) })

	if status := statusServiceTask(path).Message; !strings.Contains(status, "not installed") {
		t.Fatalf("statusServiceTask() before install = %q, want not installed", status)
	}

	err := installServiceTask(path)
	if err != nil {
		t.Fatalf("installServiceTask() error = %v", err)
	}

	err = installServiceTask(path)
	if !derrors.IsCode(err, derrors.CodeInvalidInput) {
		t.Errorf("second installServiceTask() error = %v, want %v", err, derrors.CodeInvalidInput)
	}

	status := statusServiceTask(path).Message
	if !strings.HasPrefix(status, "Service installed: ") ||
		!strings.Contains(status, "enabled at login") {
		t.Errorf("statusServiceTask() after install = %q, want installed and enabled", status)
	}

	err = driveServiceTask("stop", path, disableAndStopTask)
	if err != nil {
		t.Fatalf("stop error = %v", err)
	}

	if status := statusServiceTask(path).Message; !strings.Contains(status, "disabled at login") {
		t.Errorf("statusServiceTask() after stop = %q, want disabled at login", status)
	}

	err = driveServiceTask("restart", path, restartTask)
	if !derrors.IsCode(err, derrors.CodeInvalidInput) {
		t.Errorf("restart of a stopped task error = %v, want %v", err, derrors.CodeInvalidInput)
	}

	err = driveServiceTask("start", path, enableAndRunTask)
	if err != nil {
		t.Fatalf("start error = %v", err)
	}

	if status := statusServiceTask(path).Message; !strings.Contains(status, "enabled at login") ||
		strings.Contains(status, "disabled at login") {
		t.Errorf("statusServiceTask() after start = %q, want enabled at login", status)
	}

	err = driveServiceTask("restart", path, restartTask)
	if err != nil {
		t.Errorf("restart error = %v", err)
	}

	err = uninstallServiceTask(path)
	if err != nil {
		t.Fatalf("uninstallServiceTask() error = %v", err)
	}

	if status := statusServiceTask(path).Message; !strings.Contains(status, "not installed") {
		t.Errorf("statusServiceTask() after uninstall = %q, want not installed", status)
	}

	err = uninstallServiceTask(path)
	if err != nil {
		t.Errorf("uninstallServiceTask() on nothing = %v, want nil", err)
	}
}

func TestDriveServiceTask_NotInstalled(t *testing.T) {
	path := testTaskPath(t)
	requireTaskScheduler(t, path)

	err := driveServiceTask("start", path, enableAndRunTask)
	if !derrors.IsCode(err, derrors.CodeInvalidInput) {
		t.Fatalf("driveServiceTask() error = %v, want %v", err, derrors.CodeInvalidInput)
	}

	if !strings.Contains(err.Error(), "neru services install") {
		t.Errorf("driveServiceTask() message = %q, want it to name the next step", err.Error())
	}
}
