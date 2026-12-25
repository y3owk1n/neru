//go:build linux

package linux

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/gnomeshell"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// waylandFocusedApplicationPID finds the focused app's PID by matching the
// wlr-foreign-toplevel app_id against /proc. A miss is CodeNotSupported.
func waylandFocusedApplicationPID() (int, error) {
	appID, ok := WaylandFocusedAppID()

	return focusedApplicationPIDFromAppID(appID, ok)
}

// gnomeFocusedApplicationPID matches the app the GNOME extension reports. A
// missing extension is an error, distinct from an unfocused desktop.
func gnomeFocusedApplicationPID() (int, error) {
	bridge := gnomeshell.Shared(nil)
	bridge.EnsureStarted()

	window, found, err := bridge.Focused()
	if err != nil {
		return 0, derrors.Wrap(
			err,
			derrors.CodeNotSupported,
			"FocusedApplicationPID: no GNOME focused-app source",
		)
	}

	return focusedApplicationPIDFromAppID(window.AppID, found)
}

func focusedApplicationPIDFromAppID(appID string, ok bool) (int, error) {
	if !ok || appID == "" {
		return 0, waylandNoFocusedAppError()
	}

	pid, found := resolvePIDByAppID(appID, "/proc")
	if !found {
		// A window is focused. Only the app_id match missed.
		return 0, derrors.Newf(
			derrors.CodeNotSupported,
			"FocusedApplicationPID: Wayland exposes no PID for the focused app (app_id=%q) and no /proc match was found",
			appID,
		)
	}

	return pid, nil
}

// waylandNoFocusedAppError explains an empty foreign-toplevel answer. It wraps
// errNoFocusedWindow like the X11 path (#1495), except without CGO.
// It can't yet tell an unbound manager apart, which WaylandFocusedAppID also
// reports as false.
func waylandNoFocusedAppError() error {
	if !nativeBackendsCompiledIn {
		return derrors.New(
			derrors.CodeNotSupported,
			"FocusedApplicationPID: this binary was built without CGO, so the "+
				"foreign-toplevel client that reports the focused app_id is absent",
		)
	}

	return derrors.Wrap(
		errNoFocusedWindow,
		derrors.CodeNotSupported,
		"FocusedApplicationPID: no focused app_id available on this Wayland compositor",
	)
}

// resolvePIDByAppID scans procRoot (normally "/proc") for a process matching
// appID. Heuristic, so misses happen.
func resolvePIDByAppID(appID, procRoot string) (int, bool) {
	entries, err := os.ReadDir(procRoot)
	if err != nil {
		return 0, false
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue // not a process directory
		}

		procDir := filepath.Join(procRoot, entry.Name())
		comm := readProcComm(procDir)
		exeBase := readProcExeBase(procDir)
		cmdlineBase := readProcCmdlineBase(procDir)

		if appIDMatchesProcess(appID, comm, exeBase, cmdlineBase) {
			return pid, true
		}
	}

	return 0, false
}

// readProcComm returns the trimmed <procDir>/comm, or "". The kernel truncates
// it to 15 characters.
func readProcComm(procDir string) string {
	data, err := os.ReadFile(filepath.Join(procDir, "comm"))
	if err != nil {
		return ""
	}

	return strings.TrimSpace(string(data))
}

// readProcExeBase returns the basename of the <procDir>/exe target, or "" if
// unreadable (kernel threads, permissions, exit races).
func readProcExeBase(procDir string) string {
	target, err := os.Readlink(filepath.Join(procDir, "exe"))
	if err != nil {
		return ""
	}

	// A deleted executable shows up as "/path/to/bin (deleted)".
	target = strings.TrimSuffix(target, " (deleted)")

	return filepath.Base(target)
}

// readProcCmdlineBase returns the basename of argv[0] from <procDir>/cmdline,
// or "". cmdline args are NUL-separated.
func readProcCmdlineBase(procDir string) string {
	data, err := os.ReadFile(filepath.Join(procDir, "cmdline"))
	if err != nil {
		return ""
	}

	argv0, _, _ := strings.Cut(string(data), "\x00")

	argv0 = strings.TrimSpace(argv0)
	if argv0 == "" {
		return ""
	}

	return filepath.Base(argv0)
}

// appIDMatchesProcess reports whether app_id likely refers to a process with
// this comm, exe or argv[0] basename. It compares the full app_id and its last
// dotted segment ("org.kde.konsole" to "konsole"), ignoring case. Exact
// matches only, so "code" doesn't match "codeium".
func appIDMatchesProcess(appID, comm, exeBase, cmdlineBase string) bool {
	full := strings.ToLower(strings.TrimSpace(appID))
	if full == "" {
		return false
	}

	wants := []string{full}
	if segment := lastDottedSegment(full); segment != "" && segment != full {
		wants = append(wants, segment)
	}

	candidates := []string{
		strings.ToLower(strings.TrimSpace(comm)),
		strings.ToLower(strings.TrimSpace(exeBase)),
		strings.ToLower(strings.TrimSpace(cmdlineBase)),
	}

	for _, want := range wants {
		for _, cand := range candidates {
			if cand != "" && cand == want {
				return true
			}
		}
	}

	return false
}

// lastDottedSegment returns the substring after the final '.' in appID, or ""
// when appID has no interior dot or ends with one.
func lastDottedSegment(appID string) string {
	idx := strings.LastIndex(appID, ".")
	if idx < 0 || idx == len(appID)-1 {
		return ""
	}

	return appID[idx+1:]
}
