//go:build darwin

package cli

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDaemonStderrPath expects an absolute path. launchd doesn't expand "~" or
// "$HOME" in a plist, and the shared fallback directory is world readable.
func TestDaemonStderrPath(t *testing.T) {
	home, homeErr := os.UserHomeDir()
	if homeErr != nil {
		t.Skipf("no home directory on this machine: %v", homeErr)
	}

	got, err := daemonStderrPath()
	if err != nil {
		t.Fatalf("daemonStderrPath() error = %v", err)
	}

	want := filepath.Join(home, "Library", "Logs", "neru", "daemon.err.log")
	if got != want {
		t.Errorf("daemonStderrPath() = %q, want %q", got, want)
	}
}

func TestRenderPlist_OutputPath(t *testing.T) {
	const (
		binPath    = "/Users/tester/bin/neru"
		stderrPath = "/Users/tester/Library/Logs/neru/daemon.err.log"
	)

	plist := renderPlist(binPath, stderrPath)

	testCases := []struct {
		name    string
		needle  string
		present bool
	}{
		{name: "runs the resolved binary", needle: binPath, present: true},
		{
			name:    "redirects stderr to the given file",
			needle:  "<key>StandardErrorPath</key>\n    <string>" + stderrPath + "</string>",
			present: true,
		},
		{name: "leaves stdout unredirected", needle: "StandardOutPath", present: false},
		{name: "names no shared temp directory", needle: "/tmp", present: false},
		{name: "leaves no placeholder behind", needle: "NERU_", present: false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if strings.Contains(plist, testCase.needle) != testCase.present {
				t.Errorf(
					"rendered plist contains %q = %v, want %v:\n%s",
					testCase.needle,
					!testCase.present,
					testCase.present,
					plist,
				)
			}
		})
	}
}

func TestRenderPlist_EscapesXML(t *testing.T) {
	testCases := []struct {
		name       string
		binPath    string
		stderrPath string
		want       string
	}{
		{
			name:       "ampersand in the binary path",
			binPath:    "/Users/tester/A&B/neru",
			stderrPath: "/Users/tester/Library/Logs/neru/daemon.err.log",
			want:       "<string>/Users/tester/A&amp;B/neru</string>",
		},
		{
			name:       "angle brackets in the log path",
			binPath:    "/Users/tester/bin/neru",
			stderrPath: "/Users/tester/<logs>/daemon.err.log",
			want:       "<string>/Users/tester/&lt;logs&gt;/daemon.err.log</string>",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			plist := renderPlist(testCase.binPath, testCase.stderrPath)

			if !strings.Contains(plist, testCase.want) {
				t.Errorf("rendered plist does not contain %q:\n%s", testCase.want, plist)
			}

			decodeErr := xml.Unmarshal([]byte(plist), new(any))
			if decodeErr != nil {
				t.Errorf("rendered plist is not well-formed XML: %v", decodeErr)
			}
		})
	}
}

func TestLaunchdRunning(t *testing.T) {
	testCases := []struct {
		name    string
		printed string
		want    bool
	}{
		{
			name:    "running agent",
			printed: "gui/501/com.y3owk1n.neru = {\n\tactive count = 1\n\tstate = running\n\tpid = 42\n}\n",
			want:    true,
		},
		{
			name: "agent waiting to be relaunched",
			printed: "gui/501/com.y3owk1n.neru = {\n\tstate = not running\n" +
				"\tendpoints = {\n\t\t\"x\" = {\n\t\t\tstate = running\n\t\t}\n\t}\n}\n",
			want: false,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := launchdRunning(testCase.printed); got != testCase.want {
				t.Errorf("launchdRunning() = %v, want %v", got, testCase.want)
			}
		})
	}
}

// TestLaunchdDisabled accepts both spellings macOS has
// used in `launchctl print-disabled`.
func TestLaunchdDisabled(t *testing.T) {
	testCases := []struct {
		name    string
		printed string
		want    bool
	}{
		{
			name:    "disabled",
			printed: "\tdisabled services = {\n\t\t\"com.y3owk1n.neru\" => disabled\n\t}\n",
			want:    true,
		},
		{
			name:    "disabled on an older release",
			printed: "\tdisabled services = {\n\t\t\"com.y3owk1n.neru\" => true\n\t}\n",
			want:    true,
		},
		{
			name: "enabled while another agent is disabled",
			printed: "\tdisabled services = {\n\t\t\"com.example.other\" => disabled\n" +
				"\t\t\"com.y3owk1n.neru\" => enabled\n\t}\n",
			want: false,
		},
		{
			name:    "no entry",
			printed: "\tdisabled services = {\n\t}\n",
			want:    false,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := launchdDisabled(testCase.printed); got != testCase.want {
				t.Errorf("launchdDisabled() = %v, want %v", got, testCase.want)
			}
		})
	}
}

func TestDescribeServiceStatus_Darwin(t *testing.T) {
	const plist = "/Users/me/Library/LaunchAgents/com.y3owk1n.neru.plist"

	testCases := []struct {
		name  string
		state launchdState
		want  string
	}{
		{
			name:  "never installed",
			state: launchdState{plistPath: plist},
			want:  "Service not installed: no plist at " + plist + ". Run `neru services install` to create it",
		},
		{
			name:  "running and enabled",
			state: launchdState{installed: true, loaded: true, running: true, startsAtLogin: true},
			want:  "Service installed: running, enabled at login",
		},
		{
			name:  "loaded but not running",
			state: launchdState{installed: true, loaded: true, startsAtLogin: true},
			want:  "Service installed: loaded (not running), enabled at login",
		},
		{
			name:  "stopped by neru services stop",
			state: launchdState{installed: true},
			want:  "Service installed: stopped, disabled at login",
		},
		{
			name:  "loaded by another tool with no plist here",
			state: launchdState{loaded: true, running: true},
			want:  "Service installed: running, disabled at login",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			got := describeServiceStatus(testCase.state)
			if got != testCase.want {
				t.Errorf("describeServiceStatus() = %q, want %q", got, testCase.want)
			}
		})
	}
}
