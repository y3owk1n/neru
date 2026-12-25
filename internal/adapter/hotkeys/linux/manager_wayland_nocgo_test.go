//go:build linux && !cgo

package linux

import (
	"strings"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	eventtaplinux "github.com/y3owk1n/neru/v2/internal/adapter/eventtap/linux"
)

// TestManager_EnsureWaylandNoCgo compiles only under
// `just test-linux-nocgo`, since CI builds Linux with cgo.
func TestManager_EnsureWaylandNoCgo(t *testing.T) {
	core, logs := observer.New(zapcore.DebugLevel)

	mgr := NewManager(zap.New(core))
	// Set directly because the listener is only built on a detected Wayland
	// session, and the test host needn't be one.
	mgr.waylandHotkeys = eventtaplinux.NewGlobalHotkeyListener(nil)

	// Three attempts, like the reload and sleep recovery loops that re-register
	// on each retry.
	for range 3 {
		mgr.ensureWaylandStarted()
	}

	if mgr.waylandStarted {
		t.Error(
			"waylandStarted is true without cgo; HealthCheck would stop trying to " +
				"recover a listener that was never started",
		)
	}

	var warns []string

	for _, entry := range logs.All() {
		if entry.Level == zapcore.InfoLevel &&
			strings.Contains(entry.Message, "config keybindings are active") {
			t.Error("the manager announced active keybindings while nothing reads the keyboard")
		}

		if entry.Level == zapcore.WarnLevel {
			warns = append(warns, entry.Message)
		}
	}

	if len(warns) != 1 {
		t.Fatalf("got %d warnings across 3 attempts, want 1: %v", len(warns), warns)
	}

	if strings.Contains(warns[0], "/dev/input") {
		t.Errorf("the no-cgo warning points the user at /dev/input permissions: %q", warns[0])
	}
}
