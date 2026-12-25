//go:build linux && cgo

package linux

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
)

// Vim's fonts, badge padding and corners are points, as on macOS and Windows.
func TestSharedOverlay_DrawVim(t *testing.T) {
	t.Parallel()

	region := image.Rect(0, 0, 1000, 700)
	style := manager.VimStyle{
		FontSize:              13,
		StatusBackgroundColor: "#0B1240",
		ModeColor:             "#6C7FD8",
		Badge: manager.VimBadge{
			FontSize: 10, Background: "#EEF2FF", Text: "#17327A", Border: "#465FBC",
			BorderWidth: 1, PaddingX: 6, PaddingY: 4, BorderRadius: -1,
		},
	}

	draw := func(scale float64, scene manager.VimScene) *recordingSurface {
		surface := &recordingSurface{scale: scale}
		overlay := &sharedOverlay{srf: surface}
		overlay.DrawVim(scene, style)

		return surface
	}

	label := manager.VimScene{
		Labels: []manager.VimLabel{{Text: "a", Bounds: image.Rect(300, 200, 308, 216)}},
	}
	base := draw(1, label)

	if len(base.rects) != 1 || len(base.texts) != 1 {
		t.Fatalf("drew %d rects and %d texts at scale 1, want one label badge and its text",
			len(base.rects), len(base.texts))
	}

	tests := []struct {
		name  string
		scale float64
	}{
		{name: "scale 1", scale: 1},
		{name: "scale 2", scale: 2},
	}

	for _, testCase := range tests {
		t.Run(testCase.name+" label", func(t *testing.T) {
			t.Parallel()

			surface := draw(testCase.scale, label)
			box, text := surface.rects[0], surface.texts[0]

			if want := base.texts[0].fontSize * testCase.scale; text.fontSize != want {
				t.Errorf("label font = %v, want %v", text.fontSize, want)
			}

			wantHeight := float64(base.rects[0].bounds.Dy()) * testCase.scale
			if diff := float64(box.bounds.Dy()) - wantHeight; diff < -1 || diff > 1 {
				t.Errorf("badge height = %d, want about %v", box.bounds.Dy(), wantHeight)
			}

			if want := base.rects[0].radius * testCase.scale; box.radius != want {
				t.Errorf("badge radius = %v, want %v", box.radius, want)
			}
		})

		// The mode leaves the strip VimStatusBar reports out of what it reads,
		// so it must match the bar drawn.
		t.Run(testCase.name+" status bar", func(t *testing.T) {
			t.Parallel()

			surface := draw(testCase.scale, manager.VimScene{Region: region, Mode: "NORMAL"})
			want := manager.VimStatusBar(region, manager.ScaleVimStyle(style, testCase.scale))

			for _, rect := range surface.rects {
				if rect.fill == 0xFF0B1240 {
					if rect.bounds != want {
						t.Errorf("status bar = %v, want the strip %v", rect.bounds, want)
					}

					return
				}
			}

			t.Fatalf("no status bar drawn in %v", surface.rects)
		})
	}
}
