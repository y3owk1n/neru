//go:build linux

package inject

import (
	"strings"
	"sync"

	"github.com/y3owk1n/neru/v2/internal/adapter/eventtap/tap"
	linuxplatform "github.com/y3owk1n/neru/v2/internal/adapter/platform/linux"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

// Global because FeedKeyX11 is a package function. Wired in
// internal/app/wiring_platform_linux.go. Nil in the CLI and tests.
var (
	keyboardYielderMu sync.RWMutex
	keyboardYielder   tap.KeyboardYielder
)

// SetKeyboardYielder wires the live event tap into X11 key feeding. Passing
// nil unwires it.
func SetKeyboardYielder(yielder tap.KeyboardYielder) {
	keyboardYielderMu.Lock()
	keyboardYielder = yielder
	keyboardYielderMu.Unlock()
}

// parseX11Chord splits key into the modifiers to hold and the evdev code to
// tap, placing a character with resolve.
func parseX11Chord(key string, resolve linuxplatform.LayoutKey) (action.Modifiers, uint32, error) {
	names, keycode, err := linuxplatform.ParseFeedKey(key, resolve)
	if err != nil {
		return 0, 0, err
	}

	modifiers, err := action.ParseModifiers(strings.Join(names, ","))

	return modifiers, keycode, err
}

// YieldKeyboard runs send inside the wired tap's tap.KeyboardYielder, or as
// is when no tap is wired.
func YieldKeyboard(send func() error) error {
	yielder := wiredKeyboardYielder()
	if yielder == nil {
		return send()
	}

	return yielder.YieldKeyboard(send)
}

// KeysReachApp asks the wired tap whether a key typed now would reach the
// focused app. With no tap wired it would.
func KeysReachApp() error {
	yielder := wiredKeyboardYielder()
	if yielder == nil {
		return nil
	}

	return yielder.KeysReachApp()
}

func wiredKeyboardYielder() tap.KeyboardYielder {
	keyboardYielderMu.RLock()
	defer keyboardYielderMu.RUnlock()

	return keyboardYielder
}
