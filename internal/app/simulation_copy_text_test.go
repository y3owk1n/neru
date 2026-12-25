package app_test

// Journeys for copy_text: copying the selected hint's text to the clipboard,
// as a mode's action, as a select_with step and as an --on-exit step.

import (
	"context"
	"image"
	"slices"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
	"github.com/y3owk1n/neru/v2/internal/domain/event"
)

const (
	copyTextTitle     = "Save"
	stepCopyText      = "action copy_text"
	stepIdle          = "idle"
	stepSessionAction = "action session_action"
	hintsCopyText     = "hints --action copy_text"
	hintsCopyRepeat   = "hints --action copy_text --repeat"
	copyTextAction    = "copy_text"
)

// saveButton is the one-element fixture the copy journeys select.
func saveButton(t *testing.T) []*element.Element {
	t.Helper()

	return []*element.Element{simElement(t, "save", image.Rect(100, 100, 220, 140), copyTextTitle)}
}

func TestSimulation_CopyText_ModeAction(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[hintsHotkey] = []string{hintsCopyText}

	sim := newSimHarness(t, cfg, saveButton(t))

	sim.typeLabel(sim.openHints()[0])

	sim.waitFor("the text copied", func() bool { return len(sim.clipboard.Written()) == 1 })
	sim.waitMode(domain.ModeIdle)

	if got := sim.clipboard.Written(); got[0] != copyTextTitle {
		t.Errorf("clipboard = %q, want the hint's text %q", got[0], copyTextTitle)
	}

	if clicks := sim.ax.recordedClicks(); len(clicks) != 0 {
		t.Errorf("copy_text clicked %v, want no click", clicks)
	}
}

func TestSimulation_CopyText_Repeat(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[hintsHotkey] = []string{hintsCopyRepeat}

	sim := newSimHarness(t, cfg, saveButton(t))

	labels := sim.openHints()
	drawsBefore := sim.overlay.hintDrawCount()

	sim.typeLabel(labels[0])
	sim.waitFor("the text copied", func() bool { return len(sim.clipboard.Written()) == 1 })
	sim.waitFor("hints reopened", func() bool { return sim.overlay.hintDrawCount() > drawsBefore })

	sim.typeLabel(sim.overlay.lastHintLabels()[0])
	sim.waitFor("the text copied again", func() bool { return len(sim.clipboard.Written()) == 2 })

	if sim.app.CurrentMode() != domain.ModeHints {
		t.Fatalf("mode = %v, want hints still open under --repeat", sim.app.CurrentMode())
	}
}

func TestSimulation_CopyText_AsStep(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(cfg *config.Config)
		typeKey func(sim *simHarness, label string)
	}{
		{
			"a select_with entry",
			func(cfg *config.Config) {
				cfg.Hotkeys.Bindings[hintsHotkey] = []string{stepHintsClick}
				cfg.Hints.SelectWith = map[string]config.StringOrStringArray{
					selectWithCtrl: {stepCopyText, stepIdle},
				}
			},
			func(sim *simHarness, label string) { sim.typeLabelWith("Ctrl", label) },
		},
		{
			"session_action in a select_with entry of a copy session",
			func(cfg *config.Config) {
				cfg.Hotkeys.Bindings[hintsHotkey] = []string{hintsCopyText}
				cfg.Hints.SelectWith = map[string]config.StringOrStringArray{
					selectWithCtrl: {stepSessionAction, stepIdle},
				}
			},
			func(sim *simHarness, label string) { sim.typeLabelWith("Ctrl", label) },
		},
		{
			"an --on-exit step after a click",
			func(cfg *config.Config) {
				cfg.Hotkeys.Bindings[hintsHotkey] = []string{
					"hints --action=left_click --on-exit='" + stepCopyText + "'",
				}
			},
			func(sim *simHarness, label string) { sim.typeLabel(label) },
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cfg := simConfig()
			testCase.mutate(cfg)

			sim := newSimHarness(t, cfg, saveButton(t))

			testCase.typeKey(sim, sim.openHints()[0])

			sim.waitFor("the text copied", func() bool {
				return slices.Equal(sim.clipboard.Written(), []string{copyTextTitle})
			})
			sim.waitMode(domain.ModeIdle)
		})
	}
}

func TestSimulation_CopyText_InvalidInput(t *testing.T) {
	runCopyText := func(sim *simHarness) ipc.Response {
		return sim.app.HandleCommand(context.Background(), ipc.Command{
			Action: domain.CommandAction,
			Args:   []string{"copy_text"},
		})
	}

	t.Run("no hint selected", func(t *testing.T) {
		sim := newSimHarness(t, simConfig(), saveButton(t))

		resp := runCopyText(sim)
		if resp.Success || resp.Code != ipc.CodeInvalidInput {
			t.Fatalf("copy_text with no selection = %+v, want ERR_INVALID_INPUT", resp)
		}
	})

	t.Run("a hint with no text", func(t *testing.T) {
		cfg := simConfig()
		cfg.Hotkeys.Bindings[hintsHotkey] = []string{hintsCopyText}

		blank := simElement(t, "shape", image.Rect(100, 100, 220, 140), "")
		sim := newSimHarness(t, cfg, []*element.Element{blank})

		sim.typeLabel(sim.openHints()[0])
		sim.waitMode(domain.ModeIdle)

		// Give a wrong copy time to show up.
		time.Sleep(postSelectionQuiet)

		if got := sim.clipboard.Written(); len(got) != 0 {
			t.Fatalf("clipboard = %q, want nothing written for a hint with no text", got)
		}

		resp := runCopyText(sim)
		if resp.Success || resp.Code != ipc.CodeActionFailed {
			t.Fatalf("copy_text on a hint with no text = %+v, want ERR_ACTION_FAILED", resp)
		}
	})
}

func TestSimulation_CopyText_SearchConfirm(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[hintsHotkey] = []string{"hints --action copy_text --search"}

	elements := threeButtons(t)
	sim := newSimHarness(t, cfg, elements)

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("search input asked for", func() bool {
		return sim.overlay.searchInputAskCount() > 0
	})

	sim.press("c", "a", "n", "c", "e", "l")
	sim.waitFor("hints narrowed to the query", func() bool {
		return len(sim.overlay.lastHintLabels()) == 1
	})

	sim.press("Return")

	sim.waitFor("the match copied", func() bool {
		return slices.Equal(sim.clipboard.Written(), []string{"Cancel"})
	})
	sim.waitMode(domain.ModeIdle)

	if clicks := sim.ax.recordedClicks(); len(clicks) != 0 {
		t.Errorf("confirming a copy_text search clicked %v, want no click", clicks)
	}
}

func TestSimulation_CopyText_SlowClipboard(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[hintsHotkey] = []string{hintsCopyText}

	sim := newSimHarness(t, cfg, saveButton(t))

	writing := make(chan struct{})
	release := make(chan struct{})
	sim.clipboard.WriteTextFunc = func(context.Context, string) error {
		close(writing)
		<-release

		return nil
	}

	sim.typeLabel(sim.openHints()[0])

	select {
	case <-writing:
	case <-time.After(simWaitHeadroom):
		t.Fatal("the clipboard write never started")
	}

	pressed := make(chan struct{})

	go func() {
		sim.press("Escape")
		close(pressed)
	}()

	select {
	case <-pressed:
	case <-time.After(simWaitHeadroom):
		close(release)
		t.Fatal("a key pressed during the clipboard write waited for it")
	}

	close(release)

	sim.waitMode(domain.ModeIdle)
	sim.waitFor("the text copied", func() bool { return len(sim.clipboard.Written()) == 1 })
}

func TestSimulation_CopyText_ExitAction(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[hintsHotkey] = []string{hintsCopyText}

	elements := saveButton(t)
	sim := newSimHarness(t, cfg, elements)
	events := subscribeEvents(t, sim)

	sim.typeLabel(sim.openHints()[0])
	sim.waitMode(domain.ModeIdle)

	completed := modeExit(domain.ModeNameHints, event.ExitCompleted)
	completed.Action = copyTextAction

	events.expect(
		modeEnter(domain.ModeNameHints),
		hintsSelection(copyTextAction, elements[0].Center()),
		completed,
	)
}

func TestSimulation_CopyText_FailedNoOnExit(t *testing.T) {
	tests := []struct {
		name  string
		title string
		write func(context.Context, string) error
	}{
		{"a hint with no text", "", nil},
		{
			"a clipboard that refuses",
			copyTextTitle,
			func(context.Context, string) error {
				return derrors.New(derrors.CodeNotSupported, "no clipboard tool found")
			},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cfg := simConfig()
			cfg.Hotkeys.Bindings[hintsHotkey] = []string{
				"hints --action copy_text --on-exit='action left_click'",
			}

			target := simElement(t, "target", image.Rect(100, 100, 220, 140), testCase.title)
			sim := newSimHarness(t, cfg, []*element.Element{target})
			sim.clipboard.WriteTextFunc = testCase.write
			events := subscribeEvents(t, sim)

			sim.typeLabel(sim.openHints()[0])
			sim.waitMode(domain.ModeIdle)

			events.expect(
				modeEnter(domain.ModeNameHints),
				hintsSelection(copyTextAction, target.Center()),
				modeExit(domain.ModeNameHints, event.ExitCancelled),
			)

			time.Sleep(postSelectionQuiet)

			if clicks := sim.ax.recordedClicks(); len(clicks) != 0 {
				t.Fatalf("--on-exit ran after a failed copy, clicking %v", clicks)
			}
		})
	}
}
