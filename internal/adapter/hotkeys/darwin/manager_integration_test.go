//go:build integration && darwin

package darwin_test

import (
	"os"
	"runtime"
	"testing"

	hotkeys "github.com/y3owk1n/neru/v2/internal/adapter/hotkeys/darwin"
	"github.com/y3owk1n/neru/v2/internal/adapter/logger"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/darwin" // Link CGO implementations
)

// Lock the main thread during init so TestMain runs on it.
func init() {
	runtime.LockOSThread()
}

// TestMain services the macOS main run loop. Registering a hotkey needs the
// layout maps and a CGEventTap, both built on the main queue, which a plain
// `go test` binary never drains.
func TestMain(m *testing.M) {
	os.Exit(darwin.RunMainLoopForTesting(m.Run))
}

// requireDesktop skips unless the run opted into tests that drive the real
// desktop. `just test-desktop` sets the variable.
func requireDesktop(t *testing.T) {
	t.Helper()

	if os.Getenv("NERU_DESKTOP_TESTS") == "" {
		t.Skip("skipping desktop-driving test; run `just test-desktop` to include it")
	}
}

func TestManagerRegisterRealOS(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	requireDesktop(t)

	// Creating a CGEventTap needs the Accessibility grant, which a `go test`
	// binary usually lacks. `just test-desktop` runs it on a granted machine.
	if !darwin.CheckAccessibilityPermissions() {
		t.Skip(
			"macOS Accessibility permission is not granted to this process, so a " +
				"CGEventTap cannot be created; grant it under System Settings > " +
				"Privacy & Security > Accessibility to run this",
		)
	}

	log := logger.Get()
	manager := hotkeys.NewManager(log)

	// NewManager registers itself for the C callbacks. Clear it so a later test
	// doesn't fire into this manager.
	defer hotkeys.SetGlobalManager(nil)

	t.Cleanup(manager.UnregisterAll)

	t.Run("Register and Unregister", func(t *testing.T) {
		// An awkward chord, so it doesn't clash with a real shortcut.
		const key = "cmd+alt+ctrl+shift+f12"

		hotkeyID, err := manager.Register(key, func() {})
		if err != nil {
			t.Fatalf("Register(%q) error = %v, want nil", key, err)
		}

		if hotkeyID == 0 {
			t.Fatalf("Register(%q) returned zero ports.HotkeyID", key)
		}

		manager.Unregister(hotkeyID)

		// Registering the same chord again works only if Unregister released the tap.
		secondID, err := manager.Register(key, func() {})
		if err != nil {
			t.Fatalf("Register(%q) after Unregister error = %v, want nil", key, err)
		}

		manager.Unregister(secondID)
	})

	t.Run("Register Invalid Hotkey", func(t *testing.T) {
		_, err := manager.Register("invalid-hotkey", func() {})
		if err == nil {
			t.Error("Register(\"invalid-hotkey\") error = nil, want error")
		}
	})
}
