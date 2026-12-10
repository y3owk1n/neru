package recursivegrid

import (
	"image"
	"slices"
	"testing"

	"github.com/y3owk1n/neru/internal/domain"
	domainrecursivegrid "github.com/y3owk1n/neru/internal/domain/recursivegrid"
)

func TestZoom_Frame(t *testing.T) {
	t.Parallel()

	dims := domain.GridDimensions{Cols: 2, Rows: 2}
	screen := image.Rect(0, 0, 400, 400)
	picked := image.Rect(200, 200, 400, 400)
	deeper := image.Rect(300, 300, 400, 400)

	tests := []struct {
		name string
		// interruptAt is how far the first zoom got before the next depth, 0
		// for none.
		interruptAt float64
		// inPlace redraws depth 2 without animation before the next depth.
		inPlace        bool
		wantContinuing bool
	}{
		{name: "settled zoom eases in", wantContinuing: false},
		{name: "interrupted zoom continues", interruptAt: 0.5, wantContinuing: true},
		{name: "draw in place drops an interrupted zoom", interruptAt: 0.5, inPlace: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var zoom Zoom

			zoom.Drew(
				1,
				screen,
				domainrecursivegrid.ComputeGridCells(screen, dims),
				VirtualPointerState{},
			)

			pickedCells := domainrecursivegrid.ComputeGridCells(picked, dims)

			plan, animate := zoom.Plan(true, 2, picked, pickedCells, VirtualPointerState{})
			if !animate {
				t.Fatal("a depth change with animation on must zoom")
			}

			raw := 1.0
			if testCase.interruptAt > 0 {
				raw = testCase.interruptAt
			}

			cells, _, settled := zoom.Frame(plan, raw)
			if settled != (raw >= 1) {
				t.Fatalf("frame at %v reports settled %v", raw, settled)
			}

			if raw >= 1 && !slices.Equal(cells, pickedCells) {
				t.Fatalf("last frame drew %v, want the new depth's cells %v", cells, pickedCells)
			}

			if testCase.inPlace {
				zoom.Plan(false, 2, picked, pickedCells, VirtualPointerState{})
			}

			zoom.Drew(2, picked, pickedCells, VirtualPointerState{})

			next, _ := zoom.Plan(
				true,
				3,
				deeper,
				domainrecursivegrid.ComputeGridCells(deeper, dims),
				VirtualPointerState{},
			)
			if next.Continuing != testCase.wantContinuing {
				t.Errorf(
					"next zoom continuing = %v, want %v",
					next.Continuing,
					testCase.wantContinuing,
				)
			}
		})
	}
}
