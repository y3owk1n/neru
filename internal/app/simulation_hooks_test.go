package app_test

import (
	"context"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/element"
	"github.com/y3owk1n/neru/internal/domain/event"
)

// hookScrollStep is a hook step a journey can see run. The accessibility fake
// records the scroll.
const hookScrollStep = "action scroll_down"

// goosWindows is runtime.GOOS on Windows, whose shell the record steps change.
const goosWindows = "windows"

func TestSimulation_HookNoRetrigger(t *testing.T) {
	cfg := simConfig()
	cfg.Hooks.OnModeEnter = config.StringOrStringArray{"grid"}

	sim := newSimHarness(t, cfg, threeButtons(t))
	events := subscribeEvents(t, sim)

	sim.pressHotkey(hintsHotkey)

	events.expect(
		modeEnter("hints"),
		modeExit("hints", event.ExitSwitched),
		modeEnter("grid"),
	)
	events.expectNone(250 * time.Millisecond)

	sim.waitMode(domain.ModeGrid)
}

// TestSimulation_ResumeHook needs the hook to run after the resume applies.
// The event is published before it, and a mode opened then would be refused.
func TestSimulation_ResumeHook(t *testing.T) {
	cfg := simConfig()
	cfg.Hooks.OnEnable = config.StringOrStringArray{domain.ModeString(domain.ModeScroll)}

	sim := newSimHarness(t, cfg, nil)

	sim.app.SetEnabled(false)
	sim.app.SetEnabled(true)

	sim.waitMode(domain.ModeScroll)
}

func TestSimulation_HooksWaitWhileStopped(t *testing.T) {
	cfg := simConfig()
	cfg.Hooks.OnAppFocus = config.StringOrStringArray{hookScrollStep}

	sim := newSimHarness(t, cfg, nil)

	sim.app.SetEnabled(false)
	sim.focusApp("Some Editor", "com.example.editor")

	time.Sleep(250 * time.Millisecond)

	if scrolls := sim.ax.recordedScrolls(); len(scrolls) > 0 {
		t.Fatalf("hook ran while Neru was stopped: %v", scrolls)
	}

	sim.app.SetEnabled(true)
	sim.focusApp("Another Editor", "com.example.other")

	sim.waitFor(
		"hook scrolled after start",
		func() bool { return len(sim.ax.recordedScrolls()) > 0 },
	)
}

// recordEnvStep is an exec step that writes the variable name to the file the
// variable outVar names (see writeEnvStep in internal/app/sequence). On
// Windows it needs the shell useRecordShell sets.
func recordEnvStep(name, outVar string) string {
	if runtime.GOOS == goosWindows {
		return fmt.Sprintf(
			"exec Set-Content -NoNewline -LiteralPath $env:%s -Value $env:%s",
			outVar,
			name,
		)
	}

	return fmt.Sprintf("exec printf '%%s' \"$%s\" > \"$%s\"", name, outVar)
}

var warmRecordShell sync.Once

// useRecordShell sets the shell recordEnvStep's steps are written for. It
// also starts PowerShell once, because the first start on a fresh machine can
// take longer than a test waits for its hook.
func useRecordShell(t *testing.T, cfg *config.Config) {
	t.Helper()

	if runtime.GOOS != goosWindows {
		return
	}

	shell := []string{
		filepath.Join(
			os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe",
		),
		"-NoProfile", "-NonInteractive", "-Command",
	}
	cfg.General.Shell.Windows = shell

	warmRecordShell.Do(func() {
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
		defer cancel()

		args := append(
			slices.Clone(shell[1:]),
			"Set-Content -NoNewline -LiteralPath $env:NERU_TEST_WARM -Value ready",
		)
		command := exec.CommandContext(ctx, shell[0], args...)

		command.Env = append(os.Environ(), "NERU_TEST_WARM="+filepath.Join(t.TempDir(), "warm"))

		output, runErr := command.CombinedOutput()
		if runErr != nil {
			t.Fatalf("starting PowerShell: %v\n%s", runErr, output)
		}
	})
}

func TestSimulation_PauseClosedMode(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "with space")

	mkdirErr := os.Mkdir(dir, 0o700)
	if mkdirErr != nil {
		t.Fatalf("creating %s: %v", dir, mkdirErr)
	}

	recorded := filepath.Join(dir, "mode")
	t.Setenv("NERU_TEST_OUT", recorded)

	cfg := simConfig()
	useRecordShell(t, cfg)
	cfg.Hooks.OnModeExit = config.StringOrStringArray{recordEnvStep("NERU_MODE", "NERU_TEST_OUT")}

	sim := newSimHarness(t, cfg, nil)

	sim.pressHotkey(scrollHotkey)
	sim.waitMode(domain.ModeScroll)

	sim.app.SetEnabled(false)

	sim.waitFor("exit hook recorded the closed mode", func() bool {
		got, readErr := os.ReadFile(recorded)

		return readErr == nil &&
			strings.TrimSpace(string(got)) == domain.ModeString(domain.ModeScroll)
	})
}

func TestSimulation_ShutdownRunningHook(t *testing.T) {
	var started time.Time

	t.Cleanup(func() {
		if elapsed := time.Since(started); elapsed > simShutdownBudget {
			t.Errorf(
				"shutdown took %v with a hook running, want under %v",
				elapsed,
				simShutdownBudget,
			)
		}
	})

	cfg := simConfig()
	cfg.Hooks.OnModeEnter = config.StringOrStringArray{"action wait_for_mode_exit"}

	sim := newSimHarness(t, cfg, nil)

	t.Cleanup(func() { started = time.Now() })

	sim.pressHotkey(scrollHotkey)
	sim.waitMode(domain.ModeScroll)
}

// TestSimulation_MissionControlHooks runs the deprecated [hints]
// steps beside [hooks]. Both run until v2.
func TestSimulation_MissionControlHooks(t *testing.T) {
	cfg := simConfig()
	cfg.Hints.DetectMissionControl = true
	cfg.Hints.IncludeDockHints = true
	cfg.Hooks.OnMissionControlActivated = config.StringOrStringArray{hookScrollStep}
	cfg.Hints.OnMissionControlActivated = config.StringOrStringArray{"action scroll_up"}

	sim := newSimHarness(t, cfg, nil)
	events := subscribeEvents(t, sim)

	sim.watcher.EmitMissionControlActivated()

	events.expect(event.Event{Name: event.MissionControlActivated})
	sim.waitFor("both hooks scrolled", func() bool { return len(sim.ax.recordedScrolls()) == 2 })

	scrolls := sim.ax.recordedScrolls()
	if scrolls[0].Y*scrolls[1].Y >= 0 {
		t.Errorf("scrolls = %v, want one down from [hooks] and one up from [hints]", scrolls)
	}
}

func TestSimulation_ReadyHook(t *testing.T) {
	cfg := simConfig()
	cfg.Hooks.OnReady = config.StringOrStringArray{hookScrollStep}

	sim := newSimHarness(t, cfg, nil)

	sim.waitFor("ready hook scrolled", func() bool { return len(sim.ax.recordedScrolls()) > 0 })
}

func TestSimulation_QuitHook(t *testing.T) {
	recorded := filepath.Join(t.TempDir(), "event")
	t.Setenv("NERU_TEST_OUT", recorded)

	t.Cleanup(func() {
		got, readErr := os.ReadFile(recorded)
		if readErr != nil || string(got) != string(event.Quit) {
			t.Errorf("quit hook recorded %q (%v), want %q", got, readErr, event.Quit)
		}
	})

	cfg := simConfig()
	useRecordShell(t, cfg)
	cfg.Hooks.OnQuit = config.StringOrStringArray{
		hookScrollStep,
		recordEnvStep("NERU_EVENT", "NERU_TEST_OUT"),
	}

	sim := newSimHarness(t, cfg, nil)

	// Registered after the harness, it runs first and shuts the app down. The
	// scroll step doesn't run because only exec steps run on quit.
	t.Cleanup(func() {
		sim.app.Cleanup()

		if scrolls := sim.ax.recordedScrolls(); len(scrolls) > 0 {
			t.Errorf("quit hook ran a step that is not exec: %v", scrolls)
		}
	})
}

// TestSimulation_QuitHookTimeout leaves a child holding the
// shell's output, which keeps the step running. Shutdown waits about one second
// for it.
func TestSimulation_QuitHookTimeout(t *testing.T) {
	if runtime.GOOS == goosWindows {
		t.Skip("backgrounds a child with POSIX shell syntax")
	}

	cfg := simConfig()
	cfg.Hooks.OnQuit = config.StringOrStringArray{"exec sleep 10 &"}

	sim := newSimHarness(t, cfg, nil)

	t.Cleanup(func() {
		started := time.Now()

		sim.app.Cleanup()

		if elapsed := time.Since(started); elapsed > 3*time.Second {
			t.Errorf("shutdown took %v behind the quit hook, want about one second", elapsed)
		}
	})
}

func TestSimulation_StickyModifiersHook(t *testing.T) {
	recorded := filepath.Join(t.TempDir(), "modifiers")
	t.Setenv("NERU_TEST_OUT", recorded)

	cfg := simConfig()
	useRecordShell(t, cfg)
	cfg.Hooks.OnStickyModifiers = config.StringOrStringArray{
		recordEnvStep("NERU_MODIFIERS", "NERU_TEST_OUT"),
	}

	sim := newSimHarness(t, cfg, threeButtons(t))

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.press("__modifier_shift_down", "__modifier_shift_up")

	sim.waitFor("hook recorded the sticky set", func() bool {
		got, readErr := os.ReadFile(recorded)

		return readErr == nil && string(got) == "shift"
	})
}

func TestSimulation_SelectHookPoint(t *testing.T) {
	recorded := filepath.Join(t.TempDir(), "x")
	t.Setenv("NERU_SELECT_OUT", recorded)

	cfg := simConfig()
	useRecordShell(t, cfg)
	cfg.Hotkeys.Bindings[hintsHotkey] = []string{"hints --action left_click"}
	cfg.Hooks.OnSelect = config.StringOrStringArray{recordEnvStep("NERU_X", "NERU_SELECT_OUT")}

	save := simElement(t, "save", image.Rect(100, 100, 220, 140), "Save")
	sim := newSimHarness(t, cfg, []*element.Element{save})

	sim.pressHotkey(hintsHotkey)
	sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })
	sim.typeLabel(sim.overlay.lastHintLabels()[0])

	want := strconv.Itoa(save.Center().X)

	sim.waitFor("hook recorded the selection's x", func() bool {
		got, readErr := os.ReadFile(recorded)

		return readErr == nil && string(got) == want
	})
}

func TestSimulation_OnExitPoint(t *testing.T) {
	recorded := filepath.Join(t.TempDir(), "x")
	t.Setenv("NERU_ON_EXIT_OUT", recorded)

	cfg := simConfig()
	useRecordShell(t, cfg)
	cfg.Macros = map[string]config.StringOrStringArray{
		"record": {recordEnvStep("NERU_X", "NERU_ON_EXIT_OUT")},
	}
	cfg.Hotkeys.Bindings[hintsHotkey] = []string{
		"hints --action left_click --on-exit='macro record'",
	}

	save := simElement(t, "save", image.Rect(100, 100, 220, 140), "Save")
	sim := newSimHarness(t, cfg, []*element.Element{save})

	sim.pressHotkey(hintsHotkey)
	sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })
	sim.typeLabel(sim.overlay.lastHintLabels()[0])

	want := strconv.Itoa(save.Center().X)

	sim.waitFor("--on-exit recorded the selection's x", func() bool {
		got, readErr := os.ReadFile(recorded)

		return readErr == nil && string(got) == want
	})
}

func TestSimulation_SelectHookOpensMode(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[hintsHotkey] = []string{stepHintsRepeatClicks}
	cfg.Hooks.OnSelect = config.StringOrStringArray{stepScroll}

	sim := newSimHarness(t, cfg, threeButtons(t))

	sim.pressHotkey(hintsHotkey)
	sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })
	sim.typeLabel(sim.overlay.lastHintLabels()[0])

	sim.waitFor("click recorded", func() bool { return len(sim.ax.recordedClicks()) == 1 })
	sim.waitMode(domain.ModeScroll)
}
