//go:build windows

package windows

import (
	"image"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
	hintscomponent "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/hints"
	"github.com/y3owk1n/neru/v2/internal/config"
)

// The search badge reads as on macOS and Linux.
func TestWindowsOverlayManager_SearchLabel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		query       string
		resultCount int
		want        string
	}{
		{name: "empty query shows the prompt", query: "", resultCount: 12, want: "/ Search hints"},
		{name: "query with its match count", query: "sav", resultCount: 3, want: "/ sav  3"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			window := &recordingWindow{}
			overlayManager := &Manager{Base: manager.NewBase(zap.NewNop())}
			overlayManager.win = &winOverlay{window: window, renderMu: &overlayManager.renderMu}

			err := overlayManager.DrawHintSearchInput(
				testCase.query,
				testCase.resultCount,
				hintscomponent.NewSearchInputFrame(image.Pt(10, 20), 300),
				hintscomponent.BuildSearchInputStyle(
					config.DefaultConfig().Hints,
					fixedTheme(false),
				),
			)
			if err != nil {
				t.Fatalf("DrawHintSearchInput() error = %v", err)
			}

			if len(window.texts) != 1 || window.texts[0] != testCase.want {
				t.Errorf("painted %q, want %q", window.texts, testCase.want)
			}
		})
	}
}

// A search keystroke draws the hints, then the badge over them, so the badge
// draw must not paint the hints a second time.
func TestWindowsOverlayManager_DrawHintSearchInput(t *testing.T) {
	t.Parallel()

	hintAB := hintscomponent.NewHint("AB", image.Pt(200, 200), image.Pt(40, 20), "")
	hintAC := hintscomponent.NewHint("AC", image.Pt(400, 200), image.Pt(40, 20), "")

	tests := []struct {
		name  string
		hints []*hintscomponent.Hint
	}{
		{name: "first keystroke", hints: []*hintscomponent.Hint{hintAB, hintAC}},
		{name: "narrowing keystroke", hints: []*hintscomponent.Hint{hintAB}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			window := &recordingWindow{}
			overlayManager := &Manager{Base: manager.NewBase(zap.NewNop())}
			overlayManager.win = &winOverlay{window: window, renderMu: &overlayManager.renderMu}

			cfg := config.DefaultConfig()

			err := overlayManager.DrawHintsWithStyle(
				testCase.hints, hintscomponent.BuildStyle(cfg.Hints, fixedTheme(false)),
			)
			if err != nil {
				t.Fatalf("DrawHintsWithStyle() error = %v", err)
			}

			window.texts, window.clears = nil, 0

			err = overlayManager.DrawHintSearchInput(
				"ab", len(testCase.hints),
				hintscomponent.NewSearchInputFrame(image.Pt(10, 20), 300),
				hintscomponent.BuildSearchInputStyle(cfg.Hints, fixedTheme(false)),
			)
			if err != nil {
				t.Fatalf("DrawHintSearchInput() error = %v", err)
			}

			want := badge.SearchLabel("ab", len(testCase.hints))
			if len(window.texts) != 1 || window.texts[0] != want {
				t.Errorf("search draw painted %q, want only the badge %q", window.texts, want)
			}

			if window.clears != 0 {
				t.Errorf("search draw cleared %d times, which erases the hints under it",
					window.clears)
			}
		})
	}
}
