package keybinding_test

import (
	"testing"
	"time"

	"github.com/y3owk1n/neru/internal/app/keybinding"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/domain/state"
	"github.com/y3owk1n/neru/internal/ports"
	portmocks "github.com/y3owk1n/neru/internal/ports/mocks"
)

// Quit closes the binder before the platform event loop stops, because a
// registration on macOS waits on that loop. Close has to wait for the
// registration in progress, so none is left waiting when the loop stops. It
// also has to unregister while the loop runs and refuse later registrations, so
// nothing reaches the platform after.
func TestBinder_Close_WaitsForTheRegistrationInProgressAndRefusesLaterOnes(t *testing.T) {
	t.Parallel()

	cfg := config.DefaultConfig()
	cfg.Hotkeys.Bindings = map[string][]string{"Ctrl+Alt+G": {config.ModeNameGrid}}

	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	registrations := make(chan struct{}, 8)

	manager := &portmocks.MockHotkeyPort{}
	manager.RegisterFunc = func(string, ports.HotkeyCallback) (ports.HotkeyID, error) {
		registrations <- struct{}{}

		select {
		case entered <- struct{}{}:
			<-release
		default:
		}

		return 1, nil
	}

	appState := state.NewAppState()
	appState.SetEnabled(true)

	binder := keybinding.New(keybinding.Deps{
		Manager:     manager,
		State:       appState,
		FocusedApp:  focusedApp("com.example.app"),
		Config:      func() *config.Config { return cfg },
		RunSequence: func(string, []string) {},
	})

	go binder.RefreshFor("")

	<-entered

	closed := make(chan struct{})

	go func() {
		binder.Close()
		close(closed)
	}()

	select {
	case <-closed:
		t.Fatal("Close returned while a registration was still waiting on the platform")
	case <-time.After(50 * time.Millisecond):
	}

	close(release)

	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not return after the registration finished")
	}

	if appState.HotkeysRegistered() {
		t.Error("hotkeys still registered after Close")
	}

	before := len(registrations)
	unregistered := manager.UnregisterAllCallCount()

	binder.Unregister()
	binder.RefreshFor("com.example.other")
	binder.Restore()

	if got := len(registrations) - before; got != 0 {
		t.Errorf("%d registrations after Close, want none", got)
	}

	if got := manager.UnregisterAllCallCount() - unregistered; got != 0 {
		t.Errorf("%d unregistrations after Close, want none", got)
	}
}
