//go:build linux && cgo

package inject

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

func TestPhysicalLift_DragEndedUnderScroll(t *testing.T) {
	tests := []struct {
		name string
		run  func(lift *physicalLift)
	}{
		{
			name: "drag ends before the scroll",
			run: func(lift *physicalLift) {
				lift.acquire()
				globalWlrootsPointerState.SetDown(action.ButtonLeft, image.Point{}, 0)
				globalWlrootsPointerState.Clear(action.ButtonLeft)
				lift.restoreUnlessHeld(action.ButtonLeft)

				if !lift.lifted {
					t.Fatal("drag release restored the chord under a running scroll")
				}

				lift.release()
			},
		},
		{
			name: "scroll ends before the drag",
			run: func(lift *physicalLift) {
				globalWlrootsPointerState.SetDown(action.ButtonLeft, image.Point{}, 0)
				lift.acquire()
				lift.release()

				if !lift.lifted {
					t.Fatal("scroll release restored the chord under a held drag")
				}

				globalWlrootsPointerState.Clear(action.ButtonLeft)
				lift.restoreUnlessHeld(action.ButtonLeft)
			},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Cleanup(func() { globalWlrootsPointerState.Clear(action.ButtonLeft) })

			// The proxy is stubbed. Only who restores is under test.
			restores := 0
			lift := &physicalLift{
				liftHeld:    func() (bool, error) { return true, nil },
				restoreHeld: func() { restores++ },
			}

			testCase.run(lift)

			if lift.lifted || restores != 1 {
				t.Fatalf(
					"restores = %d, lifted = %t after every action ended, want 1 and false",
					restores,
					lift.lifted,
				)
			}

			if lift.holds != 0 {
				t.Fatalf("holds = %d after every action ended, want 0", lift.holds)
			}
		})
	}
}
