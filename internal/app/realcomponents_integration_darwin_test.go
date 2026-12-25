//go:build integration && darwin

package app_test

// Builds the app with the real macOS system port, accessibility port and
// event tap. Event tap creation degrades without Input Monitoring.
//
// Behavior tests go in simulation_journey_test.go. This file is for
// construction, startup, one real-AX mode activation, and shutdown.
//
// Skipped under -short (the CI profile). Hints needs Accessibility
// permission and a real desktop.

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/app"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/ports/mocks"
)

// requireDesktop skips unless the run opted into driving the real desktop
// (cursor, keyboard, overlays). `just test-desktop` opts in, plain `just test`
// doesn't.
func requireDesktop(t *testing.T) {
	t.Helper()

	if os.Getenv("NERU_DESKTOP_TESTS") == "" {
		t.Skip("skipping desktop-driving test; run `just test-desktop` to include it")
	}
}

func TestRealComponents_StartupModesShutdown(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping real-component test in short mode (needs Accessibility permission)")
	}

	// Activating hints reads the real AX tree and enables a real event tap,
	// which briefly intercepts the developer's keyboard.
	requireDesktop(t)

	cfg := config.DefaultConfig()

	// Overlay, IPC, watcher and hotkeys are mocked so the test opens no
	// windows, sockets or global hotkeys.
	application, err := app.New(
		app.WithConfig(cfg),
		app.WithConfigPath(""),
		app.WithIPCServer(&mocks.MockIPCPort{}),
		app.WithWatcher(&mocks.MockAppWatcherPort{}),
		app.WithOverlayPort(&simOverlayPort{}),
		app.WithHotkeyService(&simHotkeyPort{}),
	)
	if err != nil {
		t.Fatalf("app.New with real components failed: %v", err)
	}
	defer application.Cleanup()

	runDone := make(chan error, 1)

	go func() {
		runDone <- application.Run()
	}()

	waitForCondition(t, "app running", application.IsEnabled)

	if application.CurrentMode() != domain.ModeIdle {
		t.Fatalf("expected idle after startup, got %v", application.CurrentMode())
	}

	// Grid is accessibility-independent and must work against the real system
	// port on any macOS session.
	application.SetModeGrid()
	waitForCondition(t, "grid mode", func() bool {
		return application.CurrentMode() == domain.ModeGrid
	})

	application.SetModeIdle()
	waitForCondition(t, "idle mode", func() bool {
		return application.CurrentMode() == domain.ModeIdle
	})

	// Hints drives the real AX tree. On a permissioned developer machine this
	// must activate against whatever is on screen.
	application.SetModeHints()
	waitForCondition(t, "hints mode", func() bool {
		return application.CurrentMode() == domain.ModeHints
	})

	application.HandleKeyPress("Escape")
	waitForCondition(t, "idle after escape", func() bool {
		return application.CurrentMode() == domain.ModeIdle
	})

	application.Stop()

	select {
	case runErr := <-runDone:
		if runErr != nil && !errors.Is(runErr, context.Canceled) &&
			!derrors.IsCode(runErr, derrors.CodeContextCanceled) {
			t.Errorf("Run() returned an unexpected error after Stop(): %v", runErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("app did not stop within 5s")
	}
}

// waitForCondition polls cond until it holds or fails the test after 5s.
func waitForCondition(t *testing.T, desc string, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}

		time.Sleep(5 * time.Millisecond)
	}

	t.Fatalf("timed out waiting for %s", desc)
}
