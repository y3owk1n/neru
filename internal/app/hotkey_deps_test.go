package app

// The hotkey binder is built before the event tap. A method value on the nil
// eventTap interface crashes startup before anything is logged. Journeys
// can't catch it because the harness always injects a tap.

import (
	"slices"
	"testing"

	portmocks "github.com/y3owk1n/neru/v2/internal/ports/mocks"
)

func TestHotkeyBinderDeps_EarlyPublish(t *testing.T) {
	t.Parallel()

	// Nothing from phase 8 is built yet.
	app := &App{}

	deps := hotkeyBinderDeps(app)

	if deps.PublishRegisteredHotkeys == nil {
		t.Fatal("no publish hook; the taps would keep the configured table")
	}

	// Registration can run before the tap exists (systray toggle, failed
	// reload), so calling the hook must not panic either.
	deps.PublishRegisteredHotkeys([]string{"Ctrl+G"})
}

func TestHotkeyBinderDeps_Publish(t *testing.T) {
	t.Parallel()

	tap := &portmocks.MockEventTapPort{}
	app := &App{eventTap: tap}

	want := []string{"Ctrl+G", "Alt+J"}

	hotkeyBinderDeps(app).PublishRegisteredHotkeys(want)

	if got := tap.Hotkeys(); !slices.Equal(got, want) {
		t.Errorf("the tap was told %v, want %v", got, want)
	}
}
