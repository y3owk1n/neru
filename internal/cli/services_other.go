//go:build !darwin && !linux && !windows

package cli

import (
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// unsupportedServices is the error every services subcommand returns on a
// platform with no supported service manager.
func unsupportedServices(action string) error {
	return derrors.New(
		derrors.CodeNotSupported,
		"services "+action+" is supported on macOS (launchd), Linux (systemd "+
			"user units) and Windows (Task Scheduler) only",
	)
}

func installService() error {
	return unsupportedServices("install")
}

func uninstallService() error {
	return unsupportedServices("uninstall")
}

func startService() error {
	return unsupportedServices("start")
}

func stopService() error {
	return unsupportedServices("stop")
}

func restartService() error {
	return unsupportedServices("restart")
}

func statusService() serviceStatus {
	return serviceStatus{Message: "Service management is not supported on this platform"}
}
