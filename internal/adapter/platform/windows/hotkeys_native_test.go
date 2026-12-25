//go:build windows

package windows

import (
	"testing"
	"time"

	"go.uber.org/zap"
)

// TestHotkeyRegistry_HeldHotkey fakes key state
// because RegisterHotKey reports only the press.
func TestHotkeyRegistry_HeldHotkey(t *testing.T) {
	t.Parallel()

	const (
		hotkeyID   = 1
		virtualKey = 0x47
	)

	// The key reads down for the first two polls and up from the third.
	polls := 0
	registry := &HotkeyRegistry{
		callbacks:  make(map[int]hotkeyCallbacks),
		held:       make(map[int]*hotkeyHold),
		registered: make(map[int]hotkeyRegistration),
		logger:     zap.NewNop(),
		keyDown: func(uint32) bool {
			polls++

			return polls <= 2
		},
	}

	pressed := make(chan struct{}, 4)
	released := make(chan struct{}, 4)

	registry.registered[hotkeyID] = hotkeyRegistration{id: hotkeyID, virtualKey: virtualKey}
	registry.callbacks[hotkeyID] = hotkeyCallbacks{
		press:   func() { pressed <- struct{}{} },
		release: func() { released <- struct{}{} },
	}

	registry.handleHotkeyMessage(hotkeyID)
	// The autorepeat WM_HOTKEY of a key still held.
	registry.handleHotkeyMessage(hotkeyID)

	select {
	case <-pressed:
	default:
		t.Fatal("the press did not fire")
	}

	select {
	case <-pressed:
		t.Fatal("a WM_HOTKEY while held fired the press again; the binder would restart its repeat")
	default:
	}

	select {
	case <-released:
	case <-time.After(2 * time.Second):
		t.Fatal("the key read up and no release fired; the binder would repeat forever")
	}

	// The next press is a new hold, however soon it follows the release.
	registry.handleHotkeyMessage(hotkeyID)

	select {
	case <-pressed:
	default:
		t.Fatal("a press after the release fired nothing")
	}
}

// An app switch can register every hotkey again, so a long session can use up
// the ids Windows allows.
func TestHotkeyRegistry_TakeID(t *testing.T) {
	t.Parallel()

	registry := &HotkeyRegistry{
		registered: map[int]hotkeyRegistration{1: {id: 1}, 2: {id: 2}},
		nextID:     0xBFFF,
	}

	for _, want := range []int{0xBFFF, 3, 4} {
		if got := registry.takeID(); got != want {
			t.Fatalf("takeID() = %#x, want %#x", got, want)
		}
	}
}
