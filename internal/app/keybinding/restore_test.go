package keybinding_test

import (
	"context"
	"testing"

	"github.com/y3owk1n/neru/internal/app/keybinding"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/domain/state"
	"github.com/y3owk1n/neru/internal/ports"
	portmocks "github.com/y3owk1n/neru/internal/ports/mocks"
)

// focusedApp reports a fixed frontmost application.
type focusedApp string

func (f focusedApp) FocusedAppBundleID(context.Context) (string, error) { return string(f), nil }

// Restore runs after a config reload fails to apply, when hotkeys are down. An
// excluded app in front also keeps them down, so Restore must leave them down
// while that app is in front.
func TestBinder_Restore_RespectsTheExclusionList(t *testing.T) {
	t.Parallel()

	const excludedApp = "com.example.excluded"

	tests := []struct {
		name           string
		focused        string
		wantRegistered bool
	}{
		{name: "excluded app in front", focused: excludedApp, wantRegistered: false},
		{name: "other app in front", focused: "com.example.other", wantRegistered: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cfg := config.DefaultConfig()
			cfg.General.ExcludedApps = []string{excludedApp}
			cfg.Hotkeys.Bindings = map[string][]string{"Ctrl+Alt+G": {config.ModeNameGrid}}

			registrations := 0
			manager := &portmocks.MockHotkeyPort{}
			manager.RegisterFunc = func(string, ports.HotkeyCallback) (ports.HotkeyID, error) {
				registrations++

				return ports.HotkeyID(registrations), nil
			}

			appState := state.NewAppState()
			appState.SetEnabled(true)

			binder := keybinding.New(keybinding.Deps{
				Manager:     manager,
				State:       appState,
				FocusedApp:  focusedApp(test.focused),
				Config:      func() *config.Config { return cfg },
				RunSequence: func(string, []string) {},
			})

			binder.Restore()

			if got := registrations > 0; got != test.wantRegistered {
				t.Errorf(
					"registered %d hotkeys, want registration %v",
					registrations,
					test.wantRegistered,
				)
			}

			if appState.HotkeysRegistered() != test.wantRegistered {
				t.Errorf(
					"HotkeysRegistered() = %v, want %v",
					appState.HotkeysRegistered(),
					test.wantRegistered,
				)
			}
		})
	}
}
