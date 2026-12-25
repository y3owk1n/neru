//go:build !darwin

package hints_test

import (
	"image"
	"testing"
	"unsafe"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/hints"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// Nothing calls it today. See "Stubs are loud" in
// `internal/adapter/platform/AGENTS.md`.
func TestOverlay_DrawHintsOffDarwin(t *testing.T) {
	t.Parallel()

	overlay, err := hints.NewOverlayWithWindow(config.DefaultConfig().Hints, zap.NewNop(), nil)
	if err != nil {
		t.Fatalf("NewOverlayWithWindow returned error: %v", err)
	}

	drawn := []*hints.Hint{
		hints.NewHint("aa", image.Point{X: 10, Y: 10}, image.Point{X: 20, Y: 10}, ""),
	}

	for _, testCase := range []struct {
		name  string
		hints []*hints.Hint
	}{
		{name: "no hints", hints: nil},
		{name: "real hints", hints: drawn},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			drawErr := overlay.DrawHints(testCase.hints, hints.StyleMode{})
			if drawErr == nil {
				t.Fatal(
					"DrawHints returned nil off darwin; this overlay has no surface, " +
						"so a caller would read success from a draw that painted no labels",
				)
			}

			if !derrors.IsNotSupported(drawErr) {
				t.Errorf("DrawHints returned %v (code %q), want CodeNotSupported",
					drawErr, derrors.GetCode(drawErr))
			}
		})
	}
}

func TestOverlay_DrawHintsWindowed(t *testing.T) {
	t.Parallel()

	overlay, err := hints.NewOverlayWithWindow(
		config.DefaultConfig().Hints,
		zap.NewNop(),
		unsafe.Pointer(new(int)),
	)
	if err != nil {
		t.Fatalf("NewOverlayWithWindow returned error: %v", err)
	}

	for i := range 3 {
		drawErr := overlay.DrawHints(nil, hints.StyleMode{})
		if !derrors.IsNotSupported(drawErr) {
			t.Fatalf(
				"DrawHints call %d returned %v, want CodeNotSupported every time",
				i+1,
				drawErr,
			)
		}
	}
}
