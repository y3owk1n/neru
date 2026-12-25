package recursivegrid

import (
	"image"
	"slices"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/domain"
	domainrecursivegrid "github.com/y3owk1n/neru/v2/internal/domain/recursivegrid"
)

func TestZoom_Frame(t *testing.T) {
	t.Parallel()

	dims := domain.GridDimensions{Cols: 2, Rows: 2}
	screen := image.Rect(0, 0, 400, 400)
	picked := image.Rect(200, 200, 400, 400)
	deeper := image.Rect(300, 300, 400, 400)

	pointerAt := func(x, y int) VirtualPointerState {
		return VirtualPointerState{Visible: true, Position: image.Pt(x, y)}
	}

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
				pointerAt(100, 100),
			)

			pickedCells := domainrecursivegrid.ComputeGridCells(picked, dims)
			pickedPointer := pointerAt(300, 300)

			plan, animate := zoom.Plan(true, time.Second, 2, picked, pickedCells, pickedPointer)
			if !animate {
				t.Fatal("a depth change with animation on must zoom")
			}

			raw := 1.0
			if testCase.interruptAt > 0 {
				raw = testCase.interruptAt
			}

			cells, pointer, settled := zoom.Frame(plan, raw)
			if settled != (raw >= 1) {
				t.Fatalf("frame at %v reports settled %v", raw, settled)
			}

			if raw >= 1 && !slices.Equal(cells, pickedCells) {
				t.Fatalf("last frame drew %v, want the new depth's cells %v", cells, pickedCells)
			}

			if raw < 1 && (slices.Equal(cells, pickedCells) || pointer == pickedPointer) {
				t.Fatalf("frame at %v already drew the new depth", raw)
			}

			if testCase.inPlace {
				zoom.Plan(false, time.Second, 2, picked, pickedCells, pickedPointer)
			}

			zoom.Drew(2, picked, pickedCells, pickedPointer)

			next, _ := zoom.Plan(
				true,
				time.Second,
				3,
				deeper,
				domainrecursivegrid.ComputeGridCells(deeper, dims),
				pointerAt(350, 350),
			)
			if next.Continuing != testCase.wantContinuing {
				t.Errorf(
					"next zoom continuing = %v, want %v",
					next.Continuing,
					testCase.wantContinuing,
				)
			}

			// A continuing zoom starts where the interrupted one left the
			// screen, any other from the depth drawn last.
			wantFrom, wantPointer := pickedCells, pickedPointer.Position
			if testCase.wantContinuing {
				wantFrom, wantPointer = cells, pointer.Position
			}

			if !slices.Equal(next.From, wantFrom) || next.FromPointer != wantPointer {
				t.Errorf(
					"next zoom starts from %v with the pointer at %v, want %v at %v",
					next.From, next.FromPointer, wantFrom, wantPointer,
				)
			}
		})
	}
}

func TestZoom_Plan(t *testing.T) {
	t.Parallel()

	dims := domain.GridDimensions{Cols: 2, Rows: 2}
	screen := image.Rect(0, 0, 400, 400)
	picked := image.Rect(200, 200, 400, 400)

	tests := []struct {
		name     string
		enabled  bool
		duration time.Duration
		depth    int
		want     bool
	}{
		{name: "depth change zooms", enabled: true, duration: time.Second, depth: 2, want: true},
		{name: "animation off paints in place", duration: time.Second, depth: 2},
		{name: "0 ms paints in place", enabled: true, depth: 2},
		{name: "same depth paints in place", enabled: true, duration: time.Second, depth: 1},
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

			_, got := zoom.Plan(
				testCase.enabled, testCase.duration, testCase.depth, picked,
				domainrecursivegrid.ComputeGridCells(picked, dims), VirtualPointerState{},
			)
			if got != testCase.want {
				t.Fatalf("animate = %v, want %v", got, testCase.want)
			}
		})
	}
}
