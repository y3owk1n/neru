package recursivegrid

import (
	"image"
	"time"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/motion"
)

// Zoom is the depth transition state Linux and Windows keep between recursive
// grid draws. It holds no lock. The backend guards it with its render lock and
// runs the frames.
type Zoom struct {
	hasLast    bool
	lastDepth  int
	lastBounds image.Rectangle
	lastRects  []image.Rectangle
	// animRects are the cells of the last transition frame, so a depth change
	// mid zoom continues from the screen.
	animRects   []image.Rectangle
	animSettled bool
	// animPointer is the pointer in the last transition frame, lastPointer in
	// the last settled draw. The next zoom starts from one of them.
	animPointer image.Point
	lastPointer VirtualPointerState
}

// ZoomPlan is one transition, fixed when it starts.
type ZoomPlan struct {
	From, To    []image.Rectangle
	FromPointer image.Point
	Pointer     VirtualPointerState
	// Continuing picks up a running transition, so the curve is linear
	// (motion.Eased).
	Continuing bool
}

// Plan returns the transition from the last draw to cells at depth. It returns
// false when the draw paints in place: animation off or 0 ms, nothing drawn
// since Forget, or the same depth. Then the last transition's cells are
// dropped.
func (z *Zoom) Plan(
	enabled bool,
	duration time.Duration,
	depth int,
	bounds image.Rectangle,
	cells []image.Rectangle,
	pointer VirtualPointerState,
) (ZoomPlan, bool) {
	if !enabled || duration <= 0 || !z.hasLast || depth == z.lastDepth || z.lastBounds.Empty() {
		z.animRects = nil

		return ZoomPlan{}, false
	}

	continuing := len(z.animRects) > 0 && !z.animSettled
	z.animSettled = false

	return ZoomPlan{
		From: motion.TransitionOrigins(cells, bounds, z.animRects, z.lastRects, z.lastBounds),
		To:   cells,
		FromPointer: motion.PointerOrigin(
			pointer.Position, z.lastPointer.Position, z.animPointer,
			z.lastPointer.Visible, continuing,
		),
		Pointer:    pointer,
		Continuing: continuing,
	}, true
}

// Frame returns plan's cells and pointer raw of the way through, from 0 to 1,
// and records them as on screen. Settled is true on the last frame.
func (z *Zoom) Frame(plan ZoomPlan, raw float64) ([]image.Rectangle, VirtualPointerState, bool) {
	progress := motion.Eased(raw, plan.Continuing)
	pointer := plan.Pointer
	pointer.Position = motion.LerpPoint(plan.FromPointer, plan.Pointer.Position, progress)

	z.animRects = motion.LerpRects(plan.From, plan.To, progress)
	z.animPointer = pointer.Position
	z.animSettled = raw >= 1

	return z.animRects, pointer, z.animSettled
}

// Drew records cells at depth as the last draw, which the next depth zooms
// from.
func (z *Zoom) Drew(
	depth int,
	bounds image.Rectangle,
	cells []image.Rectangle,
	pointer VirtualPointerState,
) {
	z.hasLast = true
	z.lastDepth = depth
	z.lastBounds = bounds
	z.lastRects = cells
	z.lastPointer = pointer
}

// Forget drops the last draw, so the next one paints in place.
func (z *Zoom) Forget() {
	z.hasLast = false
	z.animRects = nil
}
