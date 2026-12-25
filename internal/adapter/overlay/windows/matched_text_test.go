//go:build windows

package windows

import (
	"image"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
	hintscomponent "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/hints"
	"github.com/y3owk1n/neru/v2/internal/config"
)

// Only the typed prefix takes the matched color, as on macOS. The label is
// drawn whole once per color, so its glyphs keep one layout.
func TestWinOverlay_MatchedPrefix(t *testing.T) {
	t.Parallel()

	window := &recordingWindow{}
	overlay := &winOverlay{window: window, logger: zap.NewNop()}
	style := hintscomponent.BuildStyle(config.DefaultConfig().Hints, fixedTheme(false))
	hint := hintscomponent.NewHint("AB", image.Pt(400, 300), image.Pt(40, 20), "A")

	overlay.DrawHints([]*hintscomponent.Hint{hint}, style, badge.HintOnTarget)

	if len(window.texts) != 2 || window.texts[0] != "AB" || window.texts[1] != "AB" {
		t.Fatalf("painted %v, want the label twice", window.texts)
	}

	matched, rest := window.clips[0], window.clips[1]
	if matched.Max.X != rest.Min.X || matched.Empty() || rest.Empty() {
		t.Fatalf("clips %v and %v, want them to meet at the prefix", matched, rest)
	}

	if window.colors[0] != badge.ParseHexARGB(style.MatchedTextColor()) ||
		window.colors[1] != badge.ParseHexARGB(style.TextColor()) {
		t.Errorf("colors %#x, want the matched color left of the prefix", window.colors)
	}
}
