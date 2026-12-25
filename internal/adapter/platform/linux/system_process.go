//go:build linux

package linux

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// linuxApplicationNameByPID returns the process name from /proc/<pid>/comm.
func linuxApplicationNameByPID(pid int) (string, error) {
	data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "comm"))
	if err != nil {
		return "", derrors.Wrapf(
			err,
			derrors.CodeActionFailed,
			"failed to read /proc/%d/comm",
			pid,
		)
	}

	return strings.TrimSpace(string(data)), nil
}

// linuxApplicationBundleIDByPID derives an ID from argv[0] in
// /proc/<pid>/cmdline, or the process name when cmdline is empty (kernel
// threads).
func linuxApplicationBundleIDByPID(pid int) (string, error) {
	data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "cmdline"))
	if err != nil {
		return "", derrors.Wrapf(
			err,
			derrors.CodeActionFailed,
			"failed to read /proc/%d/cmdline",
			pid,
		)
	}

	parts := strings.Split(string(data), "\x00")
	if len(parts) == 0 || parts[0] == "" {
		return linuxApplicationNameByPID(pid)
	}

	return filepath.Base(parts[0]), nil
}
