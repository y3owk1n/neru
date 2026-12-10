package modes

// A global [hotkeys] chord must keep working while a mode is open. On Linux
// the in-mode capture is exclusive, so the handler has to run it.

import (
	"image"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	configpkg "github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/state"
)

const (
	// fallbackChord is a global chord as a Linux user writes it. It normalizes
	// to the `Cmd+;` the evdev tap delivers.
	fallbackChord = "Super+;"
	// fallbackSteps is the reported case cut down to the flag that matters.
	fallbackSteps = "recursive_grid --toggle"
	modeSteps     = "action left_click"
)

// fallbackHandler builds a recursive-grid handler over the two tables. It
// records what each dispatch runs and which keys the mode gets.
func fallbackHandler(
	t *testing.T,
	global map[string][]string,
	modeHotkeys map[string]configpkg.StringOrStringArray,
) (*Handler, chan string, *recordingMode) {
	t.Helper()

	appState := state.NewAppState()
	appState.SetMode(domain.ModeRecursiveGrid)

	mode := &recordingMode{keys: make(chan string, 1)}
	dispatched := make(chan string, 1)

	handler := newHandlerWithState(handlerState{
		config: &configpkg.Config{
			Hotkeys:       configpkg.HotkeysConfig{Bindings: global},
			RecursiveGrid: configpkg.RecursiveGridConfig{Hotkeys: modeHotkeys},
		},
		logger:        zap.NewNop(),
		appState:      appState,
		modifierState: state.NewModifierState(),
		modes: map[domain.Mode]Mode{
			domain.ModeRecursiveGrid: mode,
		},
		screenBounds: image.Rect(0, 0, 100, 100),
		executeActionSequence: func(_ string, steps []string, _ []string) {
			dispatched <- strings.Join(steps, ",")
		},
	})

	return handler, dispatched, mode
}

// waitForDispatch returns the steps the handler ran, or fails if none.
// handleHotkey runs the sequence on a goroutine so it can't re-enter h.mu.
func waitForDispatch(t *testing.T, dispatched chan string) string {
	t.Helper()

	select {
	case steps := <-dispatched:
		return steps
	case <-time.After(2 * time.Second):
		t.Fatal("no action sequence ran for the key")

		return ""
	}
}

func TestHandleKeyPress_GlobalChordUnbound(t *testing.T) {
	t.Parallel()

	handler, dispatched, mode := fallbackHandler(t,
		map[string][]string{fallbackChord: {fallbackSteps}},
		map[string]configpkg.StringOrStringArray{"Escape": {"idle"}},
	)

	// The chord as the evdev tap spells it.
	handler.HandleKeyPress("Cmd+;")

	if steps := waitForDispatch(t, dispatched); steps != fallbackSteps {
		t.Errorf("the chord ran %q, want the global binding %q", steps, fallbackSteps)
	}

	select {
	case key := <-mode.keys:
		t.Errorf("the chord reached the mode as %q; the fallback consumed nothing", key)
	default:
	}
}

// The mode cycling recipe in docs/guide/recipes.md relies on this.
func TestHandleKeyPress_ModeBeatsGlobal(t *testing.T) {
	t.Parallel()

	handler, dispatched, _ := fallbackHandler(t,
		map[string][]string{fallbackChord: {fallbackSteps}},
		map[string]configpkg.StringOrStringArray{fallbackChord: {modeSteps}},
	)

	handler.HandleKeyPress("Cmd+;")

	if steps := waitForDispatch(t, dispatched); steps != modeSteps {
		t.Errorf("the chord ran %q, want the mode's own binding %q", steps, modeSteps)
	}
}

func TestHandleKeyPress_GlobalBareKey(t *testing.T) {
	t.Parallel()

	handler, dispatched, mode := fallbackHandler(t,
		map[string][]string{";": {fallbackSteps}, "Shift+M": {fallbackSteps}},
		nil,
	)

	handler.HandleKeyPress(";")

	select {
	case key := <-mode.keys:
		if key != ";" {
			t.Errorf("the mode got %q, want %q", key, ";")
		}
	case steps := <-dispatched:
		t.Fatalf("the bare key ran the global binding %q", steps)
	case <-time.After(2 * time.Second):
		t.Fatal("the bare key reached neither the mode nor a binding")
	}

	// Shift alone doesn't make a shortcut. Modes bind Shift combos throughout.
	handler.HandleKeyPress("Shift+m")

	select {
	case steps := <-dispatched:
		t.Errorf("the Shift-only combo ran the global binding %q", steps)
	case <-mode.keys:
	case <-time.After(2 * time.Second):
		t.Fatal("the Shift-only combo reached neither the mode nor a binding")
	}
}

func TestHandleKeyPress_GlobalFunctionKey(t *testing.T) {
	t.Parallel()

	for _, key := range []string{"F13", "Shift+F5"} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			handler, dispatched, mode := fallbackHandler(t,
				map[string][]string{key: {fallbackSteps}},
				nil,
			)

			handler.HandleKeyPress(key)

			select {
			case steps := <-dispatched:
				if steps != fallbackSteps {
					t.Errorf("ran %q, want %q", steps, fallbackSteps)
				}
			case got := <-mode.keys:
				t.Fatalf("the mode got %q, want the global binding to run", got)
			case <-time.After(2 * time.Second):
				t.Fatal("the function key reached neither the mode nor a binding")
			}
		})
	}
}

func TestSettledGlobalHotkeys_Idle(t *testing.T) {
	t.Parallel()

	handler, _, _ := fallbackHandler(t,
		map[string][]string{fallbackChord: {fallbackSteps}},
		nil,
	)

	handler.mu.Lock()
	_, inModeGlobal := handler.settledKeymaps()
	inMode := inModeGlobal.Len()
	handler.mu.Unlock()

	if inMode == 0 {
		t.Fatal("no global chord is in force while a mode is open")
	}

	handler.appState.SetMode(domain.ModeIdle)

	handler.mu.Lock()
	_, idleGlobal := handler.settledKeymaps()
	idle := idleGlobal.Len()
	handler.mu.Unlock()

	if idle != 0 {
		t.Errorf("idle holds %d global chords, want none", idle)
	}
}

func TestHandleKeyPress_GlobalEmptyMode(t *testing.T) {
	t.Parallel()

	handler, dispatched, _ := fallbackHandler(t,
		map[string][]string{fallbackChord: {fallbackSteps}},
		nil,
	)

	handler.HandleKeyPress("Cmd+;")

	if steps := waitForDispatch(t, dispatched); steps != fallbackSteps {
		t.Errorf("the chord ran %q, want the global binding %q", steps, fallbackSteps)
	}
}

func TestHandleKeyPress_GlobalChordPerApp(t *testing.T) {
	t.Parallel()

	const focusedApp = "com.example.editor"

	overridden := "scroll --toggle"

	handler, dispatched, _ := fallbackHandler(t,
		map[string][]string{fallbackChord: {fallbackSteps}},
		nil,
	)

	handler.config.AppConfigs = []configpkg.AppConfig{
		{
			BundleID: focusedApp,
			Hotkeys: map[string]configpkg.StringOrStringArray{
				fallbackChord: {overridden},
			},
		},
	}
	handler.PublishFocusedApp(focusedApp)

	handler.HandleKeyPress("Cmd+;")

	if steps := waitForDispatch(t, dispatched); steps != overridden {
		t.Errorf("the chord ran %q, want the focused app's override %q", steps, overridden)
	}
}

// Linux named Shift chords by the typed character (Shift+:) before its key
// names left Shift out. Both spellings run the binding.
func TestHandleTypedKeyPress_ShiftedBinding(t *testing.T) {
	t.Parallel()

	for _, chord := range []string{"Shift+;", "Shift+:"} {
		t.Run(chord, func(t *testing.T) {
			t.Parallel()

			handler, dispatched, _ := fallbackHandler(t, nil,
				map[string]configpkg.StringOrStringArray{chord: {modeSteps}},
			)

			handler.HandleTypedKeyPress("Shift+;", ":")

			if steps := waitForDispatch(t, dispatched); steps != modeSteps {
				t.Errorf("the chord ran %q, want %q", steps, modeSteps)
			}
		})
	}
}

// The mode's binding wins over a global one even when only the old spelling
// names it.
func TestHandleTypedKeyPress_ModeBeatsGlobal(t *testing.T) {
	t.Parallel()

	handler, dispatched, _ := fallbackHandler(t,
		map[string][]string{"Shift+;": {fallbackSteps}},
		map[string]configpkg.StringOrStringArray{"Shift+:": {modeSteps}},
	)

	handler.HandleTypedKeyPress("Shift+;", ":")

	if steps := waitForDispatch(t, dispatched); steps != modeSteps {
		t.Errorf("the chord ran %q, want the mode's own binding %q", steps, modeSteps)
	}
}
