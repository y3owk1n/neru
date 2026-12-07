//go:build linux

package inject

import (
	"strings"
	"sync"

	"github.com/y3owk1n/neru/internal/adapter/eventtap/tap"
	linuxplatform "github.com/y3owk1n/neru/internal/adapter/platform/linux"
	"github.com/y3owk1n/neru/internal/domain/action"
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

// FeedKeyX11 types a key or chord such as "Ctrl+Shift+Space" into the focused
// window through XTest, with the tap yielded for the key. XTest returns once
// the server has handled the key, so the grab can't come back early.
// Modifiers share the click hold, so a held modifier isn't pressed twice.
func FeedKeyX11(key string) error {
	names, keycode, err := linuxplatform.ParseFeedKey(key)
	if err != nil {
		return err
	}

	modifiers, err := action.ParseModifiers(strings.Join(names, ","))
	if err != nil {
		return err
	}

	return YieldKeyboard(func() error { return x11FeedKey(modifiers, keycode) })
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
