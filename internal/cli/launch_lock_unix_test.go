//go:build !windows

package cli_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/internal/cli"
	"github.com/y3owk1n/neru/internal/ipcendpoint"
)

// TestLaunchCommand_RefusesWhileAnotherDaemonHoldsTheLock pins that a launch
// during another daemon's startup, before it answers on the socket, reports it
// as running and starts nothing.
func TestLaunchCommand_RefusesWhileAnotherDaemonHoldsTheLock(t *testing.T) {
	isolateEndpoint(t)

	release, lockErr := ipcendpoint.AcquireInstanceLock()
	if lockErr != nil {
		t.Fatalf("AcquireInstanceLock() error = %v", lockErr)
	}

	defer release()

	originalLaunchFunc := cli.LaunchFunc
	launched := 0
	cli.LaunchFunc = func(string) { launched++ }

	defer func() { cli.LaunchFunc = originalLaunchFunc }()

	launchCmd := getCmd("launch")

	var stdout bytes.Buffer

	launchCmd.SetOut(&stdout)
	defer launchCmd.SetOut(nil)

	err := launchCmd.RunE(launchCmd, []string{})
	if err != nil {
		t.Fatalf("launch RunE() error = %v", err)
	}

	if launched != 0 {
		t.Errorf("launch function called %d times, want none", launched)
	}

	if !strings.Contains(stdout.String(), "already running") {
		t.Errorf("stdout = %q, want it to say neru is already running", stdout.String())
	}
}
