//go:build linux && !cgo

package linux

import (
	"testing"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// TestGlobalHotkeyListener_StartNoCgo compiles only in a CGO_ENABLED=0 build
// such as `just test-linux-nocgo`, since CI builds Linux with cgo. Run it
// after touching the no-cgo twins. See "Stubs are loud" in
// `internal/adapter/platform/AGENTS.md`.
func TestGlobalHotkeyListener_StartNoCgo(t *testing.T) {
	listener := NewGlobalHotkeyListener(nil)

	err := listener.Start()
	if err == nil {
		t.Fatal(
			"Start returned nil without cgo; the hotkey manager would report the " +
				"user's config keybindings active while nothing reads the keyboard",
		)
	}

	if !derrors.IsNotSupported(err) {
		t.Errorf("Start returned %v (code %q), want CodeNotSupported",
			err, derrors.GetCode(err))
	}
}

func TestGlobalHotkeyListener_StartTwice(t *testing.T) {
	listener := NewGlobalHotkeyListener(nil)

	for i := range 3 {
		err := listener.Start()
		if !derrors.IsNotSupported(err) {
			t.Fatalf("Start call %d returned %v, want CodeNotSupported every time", i+1, err)
		}
	}
}

func TestGlobalHotkeyListener_NotRunning(t *testing.T) {
	listener := NewGlobalHotkeyListener(nil)

	_ = listener.Start()

	if listener.IsRunning() {
		t.Error("IsRunning reported true without cgo; no evdev reader exists")
	}
}

func TestWarmEvdevProxy_NoCgo(t *testing.T) {
	err := WarmEvdevProxy(nil)
	if !derrors.IsNotSupported(err) {
		t.Errorf("WarmEvdevProxy returned %v (code %q), want CodeNotSupported",
			err, derrors.GetCode(err))
	}
}
