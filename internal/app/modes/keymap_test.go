package modes

// The focused app is written without a lock and read under h.mu, so run these
// with -race. TestSimulation_FocusChangeRebinds tests the wiring.

import (
	"sync"
	"testing"

	"go.uber.org/zap"

	configpkg "github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
)

func TestPublishFocusedApp_Race(t *testing.T) {
	t.Parallel()

	const (
		key      = "j"
		switches = 200
		// Both apps bind the same key differently, so the keymap's steps show
		// which app it was settled for.
		baseStep     = "action left_click"
		overrideStep = "action right_click"
	)

	appState := state.NewAppState()
	appState.SetMode(domain.ModeGrid)

	// Per-app overrides make the published app reach the keymap. Without any,
	// the handler never reads it.
	cfg := &configpkg.Config{
		Grid: configpkg.GridConfig{
			Hotkeys: map[string]configpkg.StringOrStringArray{
				key: {baseStep},
			},
			AppConfigs: []configpkg.AppConfig{
				{
					BundleID: "com.example.one",
					Hotkeys: map[string]configpkg.StringOrStringArray{
						key: {overrideStep},
					},
				},
			},
		},
	}

	// Real modes, since the active mode's per-app overrides decide whether the
	// published app is read.
	handler := newHandlerWithState(handlerState{
		config:                cfg,
		logger:                zap.NewNop(),
		appState:              appState,
		modifierState:         state.NewModifierState(),
		executeActionSequence: func(string, []string, []string) {},
	})

	var publishing sync.WaitGroup

	publishing.Go(func() {
		for range switches {
			handler.PublishFocusedApp("com.example.one")
			handler.PublishFocusedApp("com.example.two")
		}
	})

	for range switches {
		handler.HandleKeyPress(key)
	}

	publishing.Wait()

	// The last published app binds the next keystroke.
	handler.PublishFocusedApp("com.example.one")

	handler.mu.Lock()
	defer handler.mu.Unlock()

	binding, bound := handler.settledKeymap().Lookup(key)
	if !bound {
		t.Fatalf("%q is unbound after the focus changes", key)
	}

	if len(binding.Steps) != 1 || binding.Steps[0] != overrideStep {
		t.Errorf("%q runs %v, want the published app's override", key, binding.Steps)
	}
}
