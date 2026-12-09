//go:build windows

package windows

import (
	"image"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/overlay/manager"
	hintscomponent "github.com/y3owk1n/neru/internal/adapter/overlay/render/hints"
	"github.com/y3owk1n/neru/internal/config"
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
