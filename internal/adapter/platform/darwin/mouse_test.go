//go:build darwin

package darwin

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/internal/domain/action"
)

// kCGEventMouseMoved and kCGMouseButtonLeft. Test files cannot import C.
const (
	eventMouseMoved = 5
	buttonLeft      = 0
)

func TestCursorStep(t *testing.T) {
	right := eventsForButton(action.ButtonRight)

	tests := []struct {
		name string
		held []action.MouseButton
		want [2]uint32
	}{
		{"no button held moves", nil, [2]uint32{eventMouseMoved, buttonLeft}},
		{
			"right held drags right",
			[]action.MouseButton{action.ButtonRight},
			[2]uint32{uint32(right.dragged), uint32(right.button)},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for _, button := range test.held {
				heldButtons.SetDown(button, image.Point{}, 0)
				t.Cleanup(func() { heldButtons.Clear(button) })
			}

			var got [2]uint32

			step := cursorStep(func(_ image.Point, eventType, button uint32) {
				got = [2]uint32{eventType, button}
			})

			err := step(image.Point{X: 10, Y: 20})
			if err != nil {
				t.Fatalf("step returned %v", err)
			}

			if got != test.want {
				t.Fatalf("step posted {eventType, button} = %v, want %v", got, test.want)
			}
		})
	}
}
