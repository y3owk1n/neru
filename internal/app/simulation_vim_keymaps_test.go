package app_test

import (
	"context"
	"image"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// vimKeymapHarness is vimHarness with [vim.keymaps.normal] set to normal.
func vimKeymapHarness(
	t *testing.T,
	normal map[string]string,
	words map[string]image.Rectangle,
	adjust ...func(*config.Config),
) *simHarness {
	t.Helper()

	cfg := simConfig()
	cfg.Hotkeys.Bindings[vimHotkey] = []string{domain.ModeNameVim}
	cfg.Vim.Keymaps.Normal = normal

	for _, apply := range adjust {
		apply(cfg)
	}

	sim := newSimHarness(t, cfg, nil)
	simWords(t, sim, words)

	return sim
}

// vimThreeWords are File and Edit on one line and Exit below them.
var vimThreeWords = map[string]image.Rectangle{
	vimWordFile: image.Rect(100, 100, 160, 130),
	vimWordEdit: image.Rect(200, 100, 260, 130),
	vimWordExit: image.Rect(100, 200, 160, 230),
}

func TestSimulation_VimKeymapsRemap(t *testing.T) {
	sim := vimKeymapHarness(t, map[string]string{
		"<Space>j": "<Plug>(jump)",
		"s":        "<Nop>",
	}, vimThreeWords)

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("s", "Space", "j", "e", "x", "i", "Return")
	vimFrameShows(sim, "cursor on the E of Exit", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(100, 200, 115, 230) && len(f.Labels) == 0
	})
}

func TestSimulation_VimKeymapsEdgeScroll(t *testing.T) {
	sim := vimKeymapHarness(t, map[string]string{"n": "j"},
		map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("n")
	sim.waitFor("the app scrolled down", func() bool {
		scrolls := sim.ax.recordedScrolls()

		return len(scrolls) == 1 && scrolls[0].Y < 0
	})
}

func TestSimulation_VimKeymapsTimeout(t *testing.T) {
	sim := vimKeymapHarness(t, map[string]string{"ww": "$"}, vimThreeWords)

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("g", "g", "0", "w", "w")
	vimFrameShows(sim, "ww ran $, onto the t of Edit", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(245, 100, 260, 130)
	})

	// The second w ended the first one's wait, so nothing runs at the timeout.
	time.Sleep(vimMapTimeoutForTest)

	if frame, _ := sim.overlay.lastVimFrame(); frame.Cursor != image.Rect(245, 100, 260, 130) {
		t.Fatalf("cursor moved to %v after ww, want it left on the t of Edit", frame.Cursor)
	}

	sim.press("0")
	vimFrameShows(sim, "cursor on the F of File", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(100, 100, 115, 130)
	})

	pressed := time.Now()

	sim.press("w")
	vimFrameShows(sim, "w ran as typed, onto the E of Edit", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(200, 100, 215, 130)
	})

	if waited := time.Since(pressed); waited < time.Second {
		t.Fatalf("w ran after %v, before the mapping timed out", waited)
	}
}

// vimMapTimeoutForTest is longer than vim mode waits for the rest of a
// mapping.
const vimMapTimeoutForTest = 1200 * time.Millisecond

func TestSimulation_VimKeymapsEscape(t *testing.T) {
	sim := vimKeymapHarness(t, map[string]string{"ww": "$"}, vimThreeWords)

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("g", "g", "0", "w", "Escape")
	vimFrameShows(sim, "cursor on the F of File, nothing held", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(100, 100, 115, 130) && f.Status.Text == ""
	})

	time.Sleep(vimMapTimeoutForTest)

	if frame, _ := sim.overlay.lastVimFrame(); frame.Cursor != image.Rect(100, 100, 115, 130) {
		t.Fatalf("the dropped w moved the cursor to %v", frame.Cursor)
	}

	sim.waitMode(domain.ModeVim)

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)
}

func TestSimulation_VimKeymapsEscapeNop(t *testing.T) {
	tests := []struct {
		name    string
		pending []string
	}{
		{name: "nothing pending"},
		{name: "a count", pending: []string{"3"}},
		{name: "an operator", pending: []string{"d"}},
		{name: "a find", pending: []string{"f"}},
		{name: "visual mode", pending: []string{"v"}},
		{name: "the command line", pending: []string{":"}},
		{name: "a search", pending: []string{"/", "e"}},
		{name: "a jump", pending: []string{"s", "e"}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			sim := vimKeymapHarness(t, map[string]string{"<Esc>": "<Nop>"}, vimThreeWords)

			sim.pressHotkey(vimHotkey)
			sim.waitMode(domain.ModeVim)

			sim.press("g", "g", "0")
			sim.press(testCase.pending...)
			sim.press("Escape", "Escape", "Escape", "w")
			vimFrameShows(sim, "a plain w, onto the E of Edit", func(f ports.VimFrame) bool {
				return f.Cursor == image.Rect(200, 100, 215, 130) &&
					f.Status.Mode == "NORMAL" && f.Status.Text == ""
			})

			sim.press(":", "q", "Return")
			sim.waitMode(domain.ModeIdle)
		})
	}
}

func TestSimulation_VimJumpCtrlC(t *testing.T) {
	sim := vimKeymapHarness(t, nil, vimThreeWords,
		func(cfg *config.Config) { cfg.General.PassthroughUnboundedKeys = true })

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	chord := keyvocab.CanonicalHotkeyForPlatform("Ctrl+C")

	sim.waitFor("Ctrl+C held back from the app", func() bool {
		return slices.Contains(sim.tap.InterceptedModifierKeys(), chord)
	})

	sim.press("g", "g", "0", "s", "e", "Ctrl+C", "w")
	vimFrameShows(sim, "a plain w, onto the E of Edit", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(200, 100, 215, 130) && f.Status.Mode == "NORMAL"
	})
}

func TestSimulation_VimKeymapsSideways(t *testing.T) {
	sim := vimKeymapHarness(t, nil,
		map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)})
	gate := gateVimReads(sim)

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)
	vimFrameShows(sim, "the activation's accurate read landed", func(f ports.VimFrame) bool {
		return !strings.Contains(f.Status.Right, "reading")
	})

	gate.armed.Store(true)

	sim.press("j")
	sim.waitFor("the app scrolled down", func() bool { return len(sim.ax.recordedScrolls()) == 1 })

	time.Sleep(vimScrollSettleForTest)
	sim.press("z")
	vimFrameShows(sim, "z waiting while the screen is read", func(f ports.VimFrame) bool {
		return f.Status.Text == "z"
	})

	close(gate.release)
	vimFrameShows(sim, "the scrolled screen read, z still waiting", func(f ports.VimFrame) bool {
		return !strings.Contains(f.Status.Right, "reading") && f.Status.Text == "z"
	})

	sim.press("l")
	sim.waitFor("the app scrolled sideways", func() bool {
		scrolls := sim.ax.recordedScrolls()

		return len(scrolls) == 2 && scrolls[1].X != 0 && scrolls[1].Y == 0
	})
}

func TestSimulation_VimKeymapsJump(t *testing.T) {
	sim := vimKeymapHarness(t, map[string]string{"sa": "x", "ex": "$"}, vimThreeWords)

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("s", "e", "x", "i", "Return")
	vimFrameShows(sim, "cursor on the E of Exit", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(100, 200, 115, 230) && len(f.Labels) == 0
	})
}

func TestSimulation_VimKeymapsSequence(t *testing.T) {
	sim := vimKeymapHarness(t, map[string]string{
		"s": "<Plug>(read-screen)<Plug>(jump)",
	}, vimThreeWords)

	var reads atomic.Int32

	read := sim.vision.ReadLinesFunc
	sim.vision.ReadLinesFunc = func(
		ctx context.Context, region image.Rectangle, level ports.TextLevel,
	) ([][]ports.TextPiece, error) {
		if level == ports.TextFast && !region.Empty() {
			reads.Add(1)
		}

		return read(ctx, region, level)
	}

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	before := reads.Load()

	sim.press("s")
	vimFrameShows(sim, "the jump waiting for text", func(f ports.VimFrame) bool {
		return f.Status.Text == "s" && f.Status.Typed
	})

	if reads.Load() != before+1 {
		t.Fatalf("s read the screen %d times, want once", reads.Load()-before)
	}

	sim.press("e", "x", "i", "Return")
	vimFrameShows(sim, "cursor on the E of Exit", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(100, 200, 115, 230)
	})
}

func TestSimulation_VimHotkeyJump(t *testing.T) {
	sim := vimKeymapHarness(t, nil, vimThreeWords, func(cfg *config.Config) {
		cfg.Hotkeys.Bindings[vimHotkey] = []string{domain.ModeNameVim, "action feed --mode s"}
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	vimFrameShows(sim, "the jump waiting for text", func(f ports.VimFrame) bool {
		return f.Status.Text == "s" && f.Status.Typed
	})

	sim.press("e", "x", "i", "Return")
	vimFrameShows(sim, "cursor on the E of Exit", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(100, 200, 115, 230)
	})
}

func TestSimulation_VimKeymapsCtrlChords(t *testing.T) {
	sim := vimKeymapHarness(t, map[string]string{"<C-j>": "<Plug>(jump)"}, vimThreeWords,
		func(cfg *config.Config) { cfg.General.PassthroughUnboundedKeys = true })

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	chord := keyvocab.CanonicalHotkeyForPlatform("Ctrl+J")

	sim.waitFor("Ctrl+J held back from the app", func() bool {
		_, blacklist := sim.tap.ModifierPassthrough()

		return slices.Contains(sim.tap.InterceptedModifierKeys(), chord) &&
			slices.Contains(blacklist, chord)
	})

	sim.press("Ctrl+j", "e", "x", "i", "Return")
	vimFrameShows(sim, "cursor on the E of Exit", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(100, 200, 115, 230)
	})
}
