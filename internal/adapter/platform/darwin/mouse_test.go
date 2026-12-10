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

func TestReleaseMoveType(t *testing.T) {
	left := eventsForButton(action.ButtonLeft)
	right := eventsForButton(action.ButtonRight)

	tests := []struct {
		name    string
		held    []action.MouseButton
		release action.MouseButton
		want    [2]uint32
	}{
		{"nothing held moves", nil, action.ButtonLeft, [2]uint32{eventMouseMoved, buttonLeft}},
		{
			"held button drags as itself",
			[]action.MouseButton{action.ButtonRight},
			action.ButtonRight,
			[2]uint32{uint32(right.dragged), uint32(right.button)},
		},
		{
			"released button wins over another held one",
			[]action.MouseButton{action.ButtonLeft, action.ButtonRight},
			action.ButtonRight,
			[2]uint32{uint32(right.dragged), uint32(right.button)},
		},
		{
			"another held button drags as that one",
			[]action.MouseButton{action.ButtonLeft},
			action.ButtonRight,
			[2]uint32{uint32(left.dragged), uint32(left.button)},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for _, button := range test.held {
				heldButtons.SetDown(button, image.Point{}, 0)
				t.Cleanup(func() { heldButtons.Clear(button) })
			}

			eventType, button := releaseMoveType(test.release)
			if got := [2]uint32{uint32(eventType), uint32(button)}; got != test.want {
				t.Fatalf("releaseMoveType(%s) = %v, want %v", test.release, got, test.want)
			}
		})
	}
}

// clickTestEpoch moves each run of TestNextClickCount far past the last, since
// the click state outlives a run.
var clickTestEpoch int64

// Each button counts its own clicks. A click continues the sequence within the
// interval and a few points of the last one.
func TestNextClickCount(t *testing.T) {
	const intervalMs = 500

	clickTestEpoch += 1_000_000_000

	first := image.Pt(100, 100)

	steps := []struct {
		name   string
		button action.MouseButton
		point  image.Point
		nowMs  int64
		want   int
	}{
		{"first click", action.ButtonLeft, first, clickTestEpoch, 1},
		{"second click close by", action.ButtonLeft, image.Pt(102, 100), clickTestEpoch + 200, 2},
		{"right starts its own count", action.ButtonRight, first, clickTestEpoch + 250, 1},
		{"right double clicks", action.ButtonRight, first, clickTestEpoch + 300, 2},
		{"left keeps counting", action.ButtonLeft, first, clickTestEpoch + 400, 3},
		{"middle starts its own count", action.ButtonMiddle, first, clickTestEpoch + 450, 1},
		{"a full interval later starts over", action.ButtonLeft, first, clickTestEpoch + 900, 1},
		{
			"a click farther away starts over",
			action.ButtonLeft,
			image.Pt(120, 100),
			clickTestEpoch + 1000,
			1,
		},
	}

	for _, step := range steps {
		got := nextClickCount(step.button, step.point, step.nowMs, intervalMs)
		if got != step.want {
			t.Errorf("%s: click count = %d, want %d", step.name, got, step.want)
		}
	}
}
