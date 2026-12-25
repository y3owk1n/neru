package keybinding_test

// Two of the three taps pass a registered chord back to its backend without
// dispatching it. A chord the backend refused must be left out of the set or
// it never runs.

import (
	"errors"
	"slices"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/app/keybinding"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
	"github.com/y3owk1n/neru/v2/internal/ports"
	portmocks "github.com/y3owk1n/neru/v2/internal/ports/mocks"
)

const (
	takenChord   = "Ctrl+Alt+G"
	refusedChord = "Ctrl+Alt+H"
)

// errChordTaken mimics a backend refusing a chord another process registered.
var errChordTaken = errors.New("hotkey already registered by another process")

func TestBinder_RegisterAcceptedChords(t *testing.T) {
	t.Parallel()

	cfg := config.DefaultConfig()
	cfg.Hotkeys.Bindings = map[string][]string{
		takenChord:   {config.ModeNameGrid},
		refusedChord: {config.ModeNameScroll},
	}

	manager := &portmocks.MockHotkeyPort{}
	manager.RegisterFunc = func(keyString string, _ ports.HotkeyCallback) (ports.HotkeyID, error) {
		if keyString == keyvocab.CanonicalHotkeyForPlatform(refusedChord) {
			return 0, errChordTaken
		}

		return 1, nil
	}

	var published []string

	appState := state.NewAppState()
	appState.SetEnabled(true)

	binder := keybinding.New(keybinding.Deps{
		Manager:                  manager,
		State:                    appState,
		Config:                   func() *config.Config { return cfg },
		RunSequence:              func(string, []string) {},
		PublishRegisteredHotkeys: func(keys []string) { published = keys },
	})

	binder.Register("")

	want := keyvocab.CanonicalHotkeyForPlatform(takenChord)
	if !slices.Contains(published, want) {
		t.Errorf("published %v, want %q among them", published, want)
	}

	if refused := keyvocab.CanonicalHotkeyForPlatform(
		refusedChord,
	); slices.Contains(
		published,
		refused,
	) {
		t.Errorf(
			"published %v, want %q absent: the backend refused it, so handing it back "+
				"to the backend would leave nothing running it",
			published, refused,
		)
	}
}
