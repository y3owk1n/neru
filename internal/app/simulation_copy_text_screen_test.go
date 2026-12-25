package app_test

// Journeys for copy_text on a hint found by capturing the screen. One with no
// text, as contour and segment find, is read while hints is open.

import (
	"context"
	"image"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

const (
	// screenText is what reading the shape fixture's box returns.
	screenText = "denotes breaking CLI changes."

	stepLeftClick = "action left_click"
)

// shapeBounds is where the shape fixture sits.
var shapeBounds = image.Rect(100, 100, 300, 130)

// textReads records the regions ReadText was asked for.
type textReads struct {
	mu    sync.Mutex
	rects []image.Rectangle
}

func (r *textReads) record(rect image.Rectangle) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.rects = append(r.rects, rect)
}

func (r *textReads) all() []image.Rectangle {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.rects)
}

// detectOne is a contour scan that finds one button at bounds.
func detectOne(
	bounds image.Rectangle,
	opts ...element.Option,
) func(context.Context, image.Rectangle, config.HintsContourConfig) ([]*element.Element, error) {
	return func(
		context.Context,
		image.Rectangle,
		config.HintsContourConfig,
	) ([]*element.Element, error) {
		found, err := element.NewElement(
			"found",
			bounds,
			element.RoleButton,
			append(opts, element.WithClickable(true))...,
		)

		return []*element.Element{found}, err
	}
}

// shapeSim starts a contour-strategy harness with one hint that has no text.
// read handles ReadText calls, which are recorded.
func shapeSim(
	t *testing.T,
	cfg *config.Config,
	read func(context.Context, image.Rectangle) (string, error),
) (*simHarness, *textReads) {
	t.Helper()

	cfg.Hints.Strategy = domain.StrategyContour

	sim := newSimHarness(t, cfg, nil)
	reads := &textReads{}

	// A capture strategy scans the focused window, so the desktop needs one.
	sim.desktop.focusWindow(image.Rect(50, 50, 900, 700))

	sim.vision.ExcludesOwnWindows = true
	sim.vision.DetectContoursFunc = detectOne(
		shapeBounds,
		element.WithSource(element.SourceContour),
	)
	sim.vision.ReadTextFunc = func(ctx context.Context, rect image.Rectangle) (string, error) {
		reads.record(rect)

		return read(ctx, rect)
	}

	return sim, reads
}

// copySession is a config whose hints hotkey copies the selected hint.
func copySession() *config.Config {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[hintsHotkey] = []string{hintsCopyText}

	return cfg
}

func readScreen(context.Context, image.Rectangle) (string, error) {
	return screenText, nil
}

func TestSimulation_CopyText_Shape(t *testing.T) {
	sim, reads := shapeSim(t, copySession(), readScreen)

	sim.typeLabel(sim.openHints()[0])

	sim.waitFor("the text copied", func() bool {
		return slices.Equal(sim.clipboard.Written(), []string{screenText})
	})

	want := []image.Rectangle{image.Rect(96, 96, 304, 134)}
	if got := reads.all(); !slices.Equal(got, want) {
		t.Errorf("ReadText regions = %v, want the hint's box and its padding %v", got, want)
	}
}

// TestSimulation_CopyText_ShapeAtScreenEdge reads no pixels past the screen.
// Linux and Windows refuse a capture that does.
func TestSimulation_CopyText_ShapeAtScreenEdge(t *testing.T) {
	sim, reads := shapeSim(t, copySession(), readScreen)
	sim.desktop.focusWindow(image.Rect(0, 0, 900, 700))
	sim.vision.DetectContoursFunc = detectOne(
		image.Rect(0, 100, 200, 130),
		element.WithSource(element.SourceContour),
	)

	sim.typeLabel(sim.openHints()[0])
	sim.waitMode(domain.ModeIdle)

	want := []image.Rectangle{image.Rect(0, 96, 204, 134)}
	if got := reads.all(); !slices.Equal(got, want) {
		t.Errorf("ReadText regions = %v, want %v", got, want)
	}
}

func TestSimulation_CopyText_ShapeUnread(t *testing.T) {
	tests := []struct {
		name string
		read func(context.Context, image.Rectangle) (string, error)
	}{
		{"a failed read", func(context.Context, image.Rectangle) (string, error) {
			return "", derrors.New(derrors.CodeActionFailed, "capture failed")
		}},
		{"a read that finds nothing", func(context.Context, image.Rectangle) (string, error) {
			return " ", nil
		}},
		{"a read past its deadline", func(ctx context.Context, _ image.Rectangle) (string, error) {
			<-ctx.Done()

			return "", ctx.Err()
		}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			sim, _ := shapeSim(t, copySession(), testCase.read)

			sim.typeLabel(sim.openHints()[0])
			sim.waitMode(domain.ModeIdle)

			if got := sim.clipboard.Written(); len(got) != 0 {
				t.Errorf("clipboard = %q, want nothing written", got)
			}
		})
	}
}

// TestSimulation_CopyText_VisionHint copies what the hints pass read, with no
// second read.
func TestSimulation_CopyText_VisionHint(t *testing.T) {
	sim, reads := shapeSim(t, copySession(), readScreen)
	sim.vision.DetectContoursFunc = detectOne(
		shapeBounds,
		element.WithSource(element.SourceVision),
		element.WithTitle(copyTextTitle),
	)

	sim.typeLabel(sim.openHints()[0])

	sim.waitFor("the text copied", func() bool {
		return slices.Equal(sim.clipboard.Written(), []string{copyTextTitle})
	})

	if got := reads.all(); len(got) != 0 {
		t.Errorf("ReadText regions = %v, want no read for a hint with text", got)
	}
}

// TestSimulation_CopyText_ShapeOverlayCaptured reads nothing where the capture
// would hold the hint labels.
func TestSimulation_CopyText_ShapeOverlayCaptured(t *testing.T) {
	sim, reads := shapeSim(t, copySession(), readScreen)
	sim.vision.ExcludesOwnWindows = false

	sim.typeLabel(sim.openHints()[0])
	sim.waitMode(domain.ModeIdle)

	if got := reads.all(); len(got) != 0 {
		t.Errorf("ReadText regions = %v, want no read", got)
	}
}

func TestSimulation_CopyText_SlowRead(t *testing.T) {
	reading := make(chan struct{})
	release := make(chan struct{})

	sim, _ := shapeSim(
		t,
		copySession(),
		func(context.Context, image.Rectangle) (string, error) {
			close(reading)
			<-release

			return screenText, nil
		},
	)

	sim.typeLabel(sim.openHints()[0])

	select {
	case <-reading:
	case <-time.After(simWaitHeadroom):
		t.Fatal("the screen read never started")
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
		t.Fatal("a key pressed during the screen read waited for it")
	}

	close(release)

	sim.waitMode(domain.ModeIdle)
}

// TestSimulation_CopyText_ShapeSelectWith reads nothing after an earlier step,
// which may have changed the screen.
func TestSimulation_CopyText_ShapeSelectWith(t *testing.T) {
	tests := []struct {
		name    string
		session string
		steps   []string
		want    []string
	}{
		{"copy first", stepHintsClick, []string{stepCopyText, stepIdle}, []string{screenText}},
		{
			"a click before the copy",
			stepHintsClick,
			[]string{stepLeftClick, stepCopyText, stepIdle},
			nil,
		},
		{
			"session_action first in a copy session",
			hintsCopyText,
			[]string{stepSessionAction, stepIdle},
			[]string{screenText},
		},
		{
			"a click before session_action in a copy session",
			hintsCopyText,
			[]string{stepLeftClick, stepSessionAction, stepIdle},
			nil,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cfg := simConfig()
			cfg.Hotkeys.Bindings[hintsHotkey] = []string{testCase.session}
			cfg.Hints.SelectWith = map[string]config.StringOrStringArray{
				selectWithCtrl: testCase.steps,
			}

			sim, reads := shapeSim(t, cfg, readScreen)

			sim.typeLabelWith("Ctrl", sim.openHints()[0])
			sim.waitMode(domain.ModeIdle)

			if got := sim.clipboard.Written(); !slices.Equal(got, testCase.want) {
				t.Errorf("clipboard = %q, want %q", got, testCase.want)
			}

			if got := reads.all(); len(got) != len(testCase.want) {
				t.Errorf("ReadText regions = %v, want %d read(s)", got, len(testCase.want))
			}
		})
	}
}

// TestSimulation_CopyText_RepeatTypedAhead types the next label while a copy
// still runs, twice. Every label typed under --repeat copies.
func TestSimulation_CopyText_RepeatTypedAhead(t *testing.T) {
	reading := make(chan struct{})
	release := make(chan struct{})

	sim, _ := shapeSim(
		t,
		repeatCopySession(),
		func(context.Context, image.Rectangle) (string, error) {
			reading <- struct{}{}

			<-release

			return screenText, nil
		},
	)

	label := sim.openHints()[0]
	sim.typeLabel(label)

	for range 2 {
		awaitCopy(t, reading)
		sim.typeLabel(label)

		release <- struct{}{}
	}

	awaitCopy(t, reading)
	close(release)

	sim.waitFor("all three copied", func() bool { return len(sim.clipboard.Written()) == 3 })

	if sim.app.CurrentMode() != domain.ModeHints {
		t.Errorf("mode = %v, want hints still open under --repeat", sim.app.CurrentMode())
	}
}

// slowCopySim is a harness over elements whose first clipboard write blocks
// until release is called. writing is closed once that write starts.
func slowCopySim(
	t *testing.T,
	cfg *config.Config,
	elements []*element.Element,
) (*simHarness, <-chan struct{}, func()) {
	t.Helper()

	sim := newSimHarness(t, cfg, elements)
	writing := make(chan struct{})
	blocked := make(chan struct{})

	var first, unblock sync.Once

	release := func() { unblock.Do(func() { close(blocked) }) }
	t.Cleanup(release)

	sim.clipboard.WriteTextFunc = func(context.Context, string) error {
		first.Do(func() {
			close(writing)
			<-blocked
		})

		return nil
	}

	return sim, writing, release
}

// awaitCopy waits for a blocked copy to signal that it started.
func awaitCopy(t *testing.T, started <-chan struct{}) {
	t.Helper()

	select {
	case <-started:
	case <-time.After(simWaitHeadroom):
		t.Fatal("the copy never started")
	}
}

func repeatCopySession() *config.Config {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[hintsHotkey] = []string{hintsCopyRepeat}

	return cfg
}

// TestSimulation_CopyText_TypedAheadEscape forgets a label typed during a copy
// once Escape leaves its hints.
func TestSimulation_CopyText_TypedAheadEscape(t *testing.T) {
	cfg := repeatCopySession()
	cfg.Hints.SelectWith = map[string]config.StringOrStringArray{selectWithCtrl: {stepLeftClick}}

	sim, writing, release := slowCopySim(t, cfg, threeButtons(t))

	labels := sim.openHints()
	sim.typeLabel(labels[0])
	awaitCopy(t, writing)
	sim.typeLabel(labels[1])
	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)

	draws := sim.overlay.hintDrawCount()

	sim.typeLabelWith("Ctrl", sim.openHints()[2])
	sim.waitFor("hints reopened after the click", func() bool {
		return len(sim.ax.recordedClicks()) == 1 && sim.overlay.hintDrawCount() > draws+1
	})
	release()

	time.Sleep(postSelectionQuiet)

	if got := sim.clipboard.Written(); len(got) != 1 {
		t.Errorf("clipboard = %q, want only the first copy", got)
	}
}

func TestSimulation_CopyText_TypedAheadBackspace(t *testing.T) {
	sim, writing, release := slowCopySim(t, repeatCopySession(), buttonRow(t))

	labels := sim.openHints()
	sim.typeLabel(labels[0])
	awaitCopy(t, writing)

	want := labels[len(labels)-1]
	sim.typeLabel(labels[0][:1])

	if resp := sim.action("backspace"); !resp.Success {
		t.Fatalf("backspace failed: %s", resp.Message)
	}

	sim.typeLabel(want)
	release()

	sim.waitFor("the second copy", func() bool { return len(sim.clipboard.Written()) == 2 })

	if got := sim.clipboard.Written()[1]; got != "Button 39" {
		t.Errorf("second copy = %q, want the corrected label's %q", got, "Button 39")
	}
}

func TestSimulation_CopyText_TypedAheadSearch(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[hintsHotkey] = []string{"hints --action copy_text --repeat --search"}

	sim, writing, release := slowCopySim(t, cfg, threeButtons(t))

	sim.pressHotkey(hintsHotkey)
	sim.waitFor("search input asked for", func() bool {
		return sim.overlay.searchInputAskCount() > 0
	})
	sim.press("s", "a", "v", "e")
	sim.press("Return")
	awaitCopy(t, writing)

	sim.press("c", "a", "n", "c", "e", "l")
	release()

	sim.waitFor("hints narrowed to the typed query", func() bool {
		return len(sim.overlay.lastHintLabels()) == 1
	})
	sim.press("Return")
	sim.waitFor("the match copied", func() bool {
		return slices.Equal(sim.clipboard.Written(), []string{copyTextTitle, "Cancel"})
	})
}

// TestSimulation_CopyText_ActivatedDuringCopy keeps hints opened with other
// flags during a copy.
func TestSimulation_CopyText_ActivatedDuringCopy(t *testing.T) {
	const clickHotkey = "Ctrl+Alt+K"

	cfg := repeatCopySession()
	cfg.Hotkeys.Bindings[clickHotkey] = []string{"hints --action left_click --repeat"}

	sim, writing, release := slowCopySim(t, cfg, threeButtons(t))

	labels := sim.openHints()
	draws := sim.overlay.hintDrawCount()

	sim.typeLabel(labels[0])
	awaitCopy(t, writing)
	sim.pressHotkey(clickHotkey)
	sim.waitFor("the click hints drawn", func() bool { return sim.overlay.hintDrawCount() > draws })

	for clicks := 1; clicks <= 2; clicks++ {
		sim.typeLabel(labels[1])
		sim.waitFor(
			"the label clicked",
			func() bool { return len(sim.ax.recordedClicks()) == clicks },
		)
		release()
		time.Sleep(postSelectionQuiet)
	}

	if got := sim.clipboard.Written(); len(got) != 1 {
		t.Errorf("clipboard = %q, want only the first copy", got)
	}
}

// TestSimulation_CopyText_RepeatSkipsUnread keeps hints open under --repeat
// when a hint has no text, so the next label still copies.
func TestSimulation_CopyText_RepeatSkipsUnread(t *testing.T) {
	reads := 0

	sim, _ := shapeSim(
		t,
		repeatCopySession(),
		func(context.Context, image.Rectangle) (string, error) {
			reads++
			if reads == 1 {
				return "", nil
			}

			return screenText, nil
		},
	)

	label := sim.openHints()[0]
	draws := sim.overlay.hintDrawCount()

	sim.typeLabel(label)
	sim.waitFor("hints reopened", func() bool { return sim.overlay.hintDrawCount() > draws })
	sim.typeLabel(label)

	sim.waitFor("the next label copied", func() bool {
		return slices.Equal(sim.clipboard.Written(), []string{screenText})
	})
}
