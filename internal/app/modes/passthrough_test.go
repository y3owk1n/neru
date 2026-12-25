package modes

import (
	"slices"
	"sync"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
	portmocks "github.com/y3owk1n/neru/v2/internal/ports/mocks"
)

func TestHandlePassthroughLocked_Stale(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.General.PassthroughUnboundedKeys = true

	appState := state.NewAppState()
	appState.SetMode(domain.ModeHints)

	handler := newHandlerWithState(handlerState{
		config:      cfg,
		logger:      zap.NewNop(),
		appState:    appState,
		modeSession: 2,
	})

	handler.passthroughTick(domain.ModeHints, 1)

	if handler.refreshHintsTimer != nil {
		t.Fatal("expected stale passthrough callback to be ignored")
	}
}

func TestPassthroughCallbackFor(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.General.PassthroughUnboundedKeys = true

	appState := state.NewAppState()
	appState.SetMode(domain.ModeHints)

	handler := newHandlerWithState(handlerState{
		config:      cfg,
		logger:      zap.NewNop(),
		appState:    appState,
		modeSession: 1,
	})

	callback := handler.passthroughCallbackFor(domain.ModeHints, true)
	if callback == nil {
		t.Fatal("expected passthrough callback")
	}

	handler.modeSession = 2

	callback()

	if handler.refreshHintsTimer != nil {
		handler.refreshHintsTimer.Stop()
		t.Fatal("expected captured passthrough callback to ignore a later mode session")
	}
}

func TestHandlePassthroughLocked_HintRefresh(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.General.PassthroughUnboundedKeys = true

	appState := state.NewAppState()
	appState.SetMode(domain.ModeHints)

	handler := newHandlerWithState(handlerState{
		config:      cfg,
		logger:      zap.NewNop(),
		appState:    appState,
		modeSession: 3,
	})

	handler.passthroughTick(domain.ModeHints, 3)

	if handler.refreshHintsTimer == nil {
		t.Fatal("expected matching passthrough callback to schedule a hint refresh")
	}

	handler.refreshHintsTimer.Stop()
}

// #1252: switching apps mid-mode left the tap's passthrough lists on the old
// app. These tests run over the four modes with per-app overrides.

const (
	// Steps the fixture bindings run. Only the binding's existence matters.
	stepLeftClick  = "action left_click"
	stepRightClick = "action right_click"

	passthroughFirstApp    = "com.apple.Safari"
	passthroughFirstChord  = "Cmd+Ctrl+G"
	passthroughSecondApp   = "com.apple.finder"
	passthroughSecondChord = "Cmd+Ctrl+H"
)

// passthroughModes is every mode that accepts per-app hotkey overrides, paired
// with the entry point that opens it and the section its overrides live in.
var passthroughModes = []struct {
	name       string
	enter      func(*Handler)
	appConfigs func(*config.Config, []config.AppConfig)
}{
	{
		name:  config.ModeNameHints,
		enter: (*Handler).SetModeHints,
		appConfigs: func(cfg *config.Config, apps []config.AppConfig) {
			cfg.Hints.AppConfigs = apps
		},
	},
	{
		name:  config.ModeNameGrid,
		enter: (*Handler).SetModeGrid,
		appConfigs: func(cfg *config.Config, apps []config.AppConfig) {
			cfg.Grid.AppConfigs = apps
		},
	},
	{
		name:  config.ModeNameRecursiveGrid,
		enter: (*Handler).SetModeRecursiveGrid,
		appConfigs: func(cfg *config.Config, apps []config.AppConfig) {
			cfg.RecursiveGrid.AppConfigs = apps
		},
	},
	{
		name:  config.ModeNameScroll,
		enter: (*Handler).SetModeScroll,
		appConfigs: func(cfg *config.Config, apps []config.AppConfig) {
			cfg.Scroll.AppConfigs = apps
		},
	},
}

// perAppPassthroughConfig binds a different modifier chord for each of two
// apps, so the tap's lists show which app they were built for.
func perAppPassthroughConfig() *config.Config {
	cfg := &config.Config{
		General: config.GeneralConfig{PassthroughUnboundedKeys: true},
	}

	apps := []config.AppConfig{
		{
			BundleID: passthroughFirstApp,
			Hotkeys: map[string]config.StringOrStringArray{
				passthroughFirstChord: {stepLeftClick},
			},
		},
		{
			BundleID: passthroughSecondApp,
			Hotkeys: map[string]config.StringOrStringArray{
				passthroughSecondChord: {stepRightClick},
			},
		},
	}

	for _, mode := range passthroughModes {
		mode.appConfigs(cfg, apps)
	}

	return cfg
}

// newPassthroughHandler builds a handler with the event tap wired and the given
// app published as focused, then opens the mode through enter.
func newPassthroughHandler(
	t *testing.T,
	cfg *config.Config,
	focusedApp string,
	enter func(*Handler),
) (*Handler, *portmocks.MockEventTapPort) {
	t.Helper()

	handler := newHandlerWithState(handlerState{
		config:                cfg,
		logger:                zap.NewNop(),
		appState:              state.NewAppState(),
		modifierState:         state.NewModifierState(),
		executeActionSequence: func(string, []string, []string) {},
	})

	tap := &portmocks.MockEventTapPort{}
	handler.SetEventTap(tap)

	handler.PublishFocusedApp(focusedApp)
	enter(handler)

	return handler, tap
}

func TestRefreshPassthroughForFocusedAppChange_Retargets(t *testing.T) {
	t.Parallel()

	const unboundChord = "Cmd+Ctrl+J"

	canonical := keyvocab.CanonicalHotkeyForPlatform

	for _, mode := range passthroughModes {
		t.Run(mode.name, func(t *testing.T) {
			t.Parallel()

			handler, tap := newPassthroughHandler(
				t,
				perAppPassthroughConfig(),
				passthroughFirstApp,
				mode.enter,
			)

			_, blacklist := tap.ModifierPassthrough()
			if !slices.Contains(blacklist, canonical(passthroughFirstChord)) {
				t.Fatalf(
					"opening the mode in the first application blacklisted %v, want %q among them",
					blacklist, canonical(passthroughFirstChord),
				)
			}

			handler.PublishFocusedApp(passthroughSecondApp)
			handler.RefreshPassthroughForFocusedAppChange()

			_, blacklist = tap.ModifierPassthrough()
			if !slices.Contains(blacklist, canonical(passthroughSecondChord)) {
				t.Errorf(
					"after the switch the blacklist is %v, want %q among them: the chord the "+
						"newly focused application binds is passed to it instead of being consumed",
					blacklist, canonical(passthroughSecondChord),
				)
			}

			if slices.Contains(blacklist, canonical(passthroughFirstChord)) {
				t.Errorf(
					"after the switch the blacklist is %v, want %q gone: nothing binds it any "+
						"more and the mode still consumes it",
					blacklist, canonical(passthroughFirstChord),
				)
			}

			want := []string{canonical(passthroughSecondChord)}
			if got := tap.InterceptedModifierKeys(); !slices.Equal(got, want) {
				t.Errorf("intercepted modifier keys = %v, want %v", got, want)
			}

			if slices.Contains(blacklist, canonical(unboundChord)) {
				t.Errorf("blacklist %v contains a chord neither application binds", blacklist)
			}
		})
	}
}

func TestRefreshPassthroughForFocusedAppChange_NoOverrides(t *testing.T) {
	t.Parallel()

	withoutOverrides := func() *config.Config {
		cfg := perAppPassthroughConfig()
		for _, mode := range passthroughModes {
			mode.appConfigs(cfg, nil)
		}

		cfg.Grid.Hotkeys = map[string]config.StringOrStringArray{
			passthroughFirstChord: {stepLeftClick},
		}

		return cfg
	}

	withPassthroughOff := func() *config.Config {
		cfg := perAppPassthroughConfig()
		cfg.General.PassthroughUnboundedKeys = false

		return cfg
	}

	tests := []struct {
		name   string
		config func() *config.Config
		// enter is nil when the mode stays idle and the tap isn't running.
		enter func(*Handler)
	}{
		{
			name:   "no mode is open",
			config: perAppPassthroughConfig,
		},
		{
			name:   "the active mode declares no per-app overrides",
			config: withoutOverrides,
			enter:  (*Handler).SetModeGrid,
		},
		{
			name:   "passthrough is switched off",
			config: withPassthroughOff,
			enter:  (*Handler).SetModeGrid,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			enter := test.enter
			if enter == nil {
				enter = func(*Handler) {}
			}

			handler, tap := newPassthroughHandler(
				t,
				test.config(),
				passthroughFirstApp,
				enter,
			)

			// Count from here so pushes from mode entry don't count.
			calls := 0
			tap.SetOnCall(func(string) { calls++ })

			handler.PublishFocusedApp(passthroughSecondApp)
			handler.RefreshPassthroughForFocusedAppChange()

			if calls != 0 {
				t.Errorf("an application switch made %d event-tap calls, want none", calls)
			}
		})
	}
}

// Fails under -race. One refresh starts per app activation.
func TestRefreshPassthroughForFocusedAppChange_Race(t *testing.T) {
	t.Parallel()

	const (
		switches = 200
		// Bound in both apps, so dispatch stays on the keymap path the refresh
		// contends with.
		sharedKey = "j"
	)

	canonical := keyvocab.CanonicalHotkeyForPlatform

	cfg := perAppPassthroughConfig()
	cfg.Grid.Hotkeys = map[string]config.StringOrStringArray{
		sharedKey: {stepLeftClick},
	}

	handler, tap := newPassthroughHandler(
		t,
		cfg,
		passthroughFirstApp,
		(*Handler).SetModeGrid,
	)

	var refreshing sync.WaitGroup

	for range 2 {
		refreshing.Go(func() {
			for range switches {
				handler.PublishFocusedApp(passthroughFirstApp)
				handler.RefreshPassthroughForFocusedAppChange()
				handler.PublishFocusedApp(passthroughSecondApp)
				handler.RefreshPassthroughForFocusedAppChange()
			}
		})
	}

	for range switches {
		handler.HandleKeyPress(sharedKey)
	}

	refreshing.Wait()

	// Both lists describe the last published app.
	handler.PublishFocusedApp(passthroughFirstApp)
	handler.RefreshPassthroughForFocusedAppChange()

	want := []string{canonical(passthroughFirstChord)}
	if got := tap.InterceptedModifierKeys(); !slices.Equal(got, want) {
		t.Errorf("intercepted modifier keys = %v after the switches, want %v", got, want)
	}
}

// Without this the Wayland evdev tap re-injects the chord and --toggle breaks.
func TestSyncModifierPassthrough_Global(t *testing.T) {
	t.Parallel()

	const globalChord = "Super+;"

	canonical := keyvocab.CanonicalHotkeyForPlatform

	cfg := &config.Config{
		General: config.GeneralConfig{PassthroughUnboundedKeys: true},
		Hotkeys: config.HotkeysConfig{
			Bindings: map[string][]string{
				globalChord: {"recursive_grid --toggle"},
				// A bare text key never applies inside a mode, so it isn't
				// consumed.
				"z": {config.ModeNameGrid},
			},
		},
		RecursiveGrid: config.RecursiveGridConfig{
			Hotkeys: map[string]config.StringOrStringArray{
				passthroughFirstChord: {stepLeftClick},
				// A bare key and a sequence are mode input, never chords.
				"k":  {"action scroll_up"},
				"gg": {"action go_top"},
			},
		},
	}

	_, tap := newPassthroughHandler(t, cfg, "", (*Handler).SetModeRecursiveGrid)

	_, blacklist := tap.ModifierPassthrough()
	for _, want := range []string{canonical(globalChord), canonical(passthroughFirstChord)} {
		if !slices.Contains(blacklist, want) {
			t.Errorf("blacklist is %v, want %q among them", blacklist, want)
		}
	}

	if slices.Contains(blacklist, canonical("z")) {
		t.Errorf("blacklist %v consumes a bare global key the mode never resolves", blacklist)
	}

	want := []string{canonical(passthroughFirstChord), canonical(globalChord)}
	slices.Sort(want)

	if got := tap.InterceptedModifierKeys(); !slices.Equal(got, want) {
		t.Errorf("intercepted modifier keys = %v, want %v", got, want)
	}
}

func TestSyncModifierPassthrough_BlacklistAliases(t *testing.T) {
	t.Parallel()

	for _, entry := range []string{"Primary+W", "Control+A", "ctrl+A"} {
		t.Run(entry, func(t *testing.T) {
			t.Parallel()

			cfg := &config.Config{
				General: config.GeneralConfig{
					PassthroughUnboundedKeys:          true,
					PassthroughUnboundedKeysBlacklist: []string{entry},
				},
			}

			_, tap := newPassthroughHandler(t, cfg, "", (*Handler).SetModeRecursiveGrid)

			_, blacklist := tap.ModifierPassthrough()
			if want := keyvocab.CanonicalHotkeyForPlatform(
				entry,
			); !slices.Contains(
				blacklist,
				want,
			) {
				t.Errorf("blacklist is %v, want %q among them", blacklist, want)
			}
		})
	}
}

// Shift alone is never passed through, so it needs no entry.
func TestSyncModifierPassthrough_SelectWith(t *testing.T) {
	t.Parallel()

	canonical := keyvocab.CanonicalHotkeyForPlatform

	cfg := &config.Config{
		General: config.GeneralConfig{PassthroughUnboundedKeys: true},
		Hints: config.HintsConfig{
			HintCharacters: "as",
			SelectWith: map[string]config.StringOrStringArray{
				"ctrl":  {stepLeftClick},
				"shift": {stepLeftClick},
			},
		},
	}

	_, tap := newPassthroughHandler(t, cfg, "", (*Handler).SetModeHints)

	want := []string{canonical("ctrl+a"), canonical("ctrl+s")}
	slices.Sort(want)

	if got := tap.InterceptedModifierKeys(); !slices.Equal(got, want) {
		t.Errorf("intercepted modifier keys = %v, want %v", got, want)
	}

	_, blacklist := tap.ModifierPassthrough()
	for _, chord := range want {
		if !slices.Contains(blacklist, chord) {
			t.Errorf("blacklist is %v, want %q among them", blacklist, chord)
		}
	}
}
