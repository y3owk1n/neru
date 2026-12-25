//go:build integration && linux && cgo

package linux

import (
	"os"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/linux/inject"
)

// TestManager_UnregisterAllDuringPress presses a grabbed key into the running
// X server, so it runs only in the desktop tier.
func TestManager_UnregisterAllDuringPress(t *testing.T) {
	if os.Getenv("NERU_DESKTOP_TESTS") == "" {
		t.Skip("skipping desktop-driving test; run `just test-desktop` to include it")
	}

	if os.Getenv("DISPLAY") == "" || platform.DetectLinuxBackend().IsWayland() {
		t.Skip("skipping: no X11 session; this presses an X11 grab")
	}

	const (
		key     = "Ctrl+Alt+Shift+F9"
		timeout = 3 * time.Second
	)

	manager := NewManager(nil)

	_, err := manager.Register(key, func() {})
	if err != nil {
		t.Fatalf("registering %s: %v", key, err)
	}

	// Hold UnregisterAll at the lock, so the press below reaches the poll loop
	// just before UnregisterAll takes it.
	manager.mu.RLock()

	done := make(chan struct{})

	go func() {
		defer close(done)

		manager.UnregisterAll()
	}()

	for manager.mu.TryRLock() {
		manager.mu.RUnlock()
		time.Sleep(time.Millisecond)
	}

	feedErr := inject.FeedKeyX11(key)

	time.Sleep(10 * x11HotkeyPollInterval)
	manager.mu.RUnlock()

	if feedErr != nil {
		t.Fatalf("pressing %s: %v", key, feedErr)
	}

	select {
	case <-done:
	case <-time.After(timeout):
		t.Fatal("UnregisterAll never returned after a hotkey press")
	}

	// The old grabs are gone, so the same chord registers and fires again.
	pressed := make(chan struct{}, 1)

	_, err = manager.Register(key, func() { pressed <- struct{}{} })
	if err != nil {
		t.Fatalf("registering %s again: %v", key, err)
	}

	defer manager.UnregisterAll()

	err = inject.FeedKeyX11(key)
	if err != nil {
		t.Fatalf("pressing %s again: %v", key, err)
	}

	select {
	case <-pressed:
	case <-time.After(timeout):
		t.Fatal("the hotkey did not fire after registering again")
	}
}
