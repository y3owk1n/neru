//go:build !darwin

package grid_test

import (
	"image"
	"testing"
	"unsafe"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/grid"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
)

// Nothing calls it today. See "Stubs are loud" in
// `internal/adapter/platform/AGENTS.md`.
func TestOverlay_DrawGridOffDarwin(t *testing.T) {
	t.Parallel()

	overlay := grid.NewOverlayWithWindow(config.DefaultConfig().Grid, zap.NewNop(), nil)

	drawn := domainGrid.NewGrid("abc", image.Rect(0, 0, 800, 600), zap.NewNop())

	for _, testCase := range []struct {
		name string
		grid *domainGrid.Grid
	}{
		{name: "no grid", grid: nil},
		{name: "real grid", grid: drawn},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			drawErr := overlay.DrawGrid(testCase.grid)
			if drawErr == nil {
				t.Fatal(
					"DrawGrid returned nil off darwin; this overlay has no surface, " +
						"so a caller would read success from a draw that painted nothing",
				)
			}

			if !derrors.IsNotSupported(drawErr) {
				t.Errorf("DrawGrid returned %v (code %q), want CodeNotSupported",
					drawErr, derrors.GetCode(drawErr))
			}
		})
	}
}

func TestOverlay_DrawGridWindowed(t *testing.T) {
	t.Parallel()

	overlay := grid.NewOverlayWithWindow(
		config.DefaultConfig().Grid,
		zap.NewNop(),
		unsafe.Pointer(new(int)),
	)

	for i := range 3 {
		err := overlay.DrawGrid(nil)
		if !derrors.IsNotSupported(err) {
			t.Fatalf("DrawGrid call %d returned %v, want CodeNotSupported every time", i+1, err)
		}
	}
}
