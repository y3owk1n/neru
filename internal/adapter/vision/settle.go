package vision

import (
	"context"
	"image"
	"sync"
	"time"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

const (
	// settleInterval is the gap between captures while waiting for a region to
	// stop changing.
	settleInterval = 40 * time.Millisecond
	// settleLimit bounds the watch, since a scroll at a page end changes
	// nothing and an animation never stops.
	settleLimit = 500 * time.Millisecond
)

// settleFrames is how a platform captures, compares and releases frames.
type settleFrames[F any] struct {
	capture func() (F, error)
	same    func(a, b F) bool
	release func(F)
}

// captureOnceChanged captures until the region differs from before and then
// holds still for one settleInterval, and returns that capture. A capture
// equal to before never counts as settled. Without before, the change counts
// as seen. At settleLimit it returns the last capture and reports unchanged if
// it still equals before.
func captureOnceChanged[F any](
	ctx context.Context,
	before F,
	hasBefore bool,
	frames settleFrames[F],
) (F, bool, error) {
	var zero F

	deadline := time.Now().Add(settleLimit)

	last, err := frames.capture()
	if err != nil {
		return zero, false, err
	}

	changed := !hasBefore || !frames.same(last, before)

	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			frames.release(last)

			return zero, false, derrors.Wrap(
				ctx.Err(),
				derrors.CodeContextCanceled,
				"operation canceled",
			)
		case <-time.After(settleInterval):
		}

		next, err := frames.capture()
		if err != nil {
			frames.release(last)

			return zero, false, err
		}

		settled := changed && frames.same(next, last)
		changed = changed || !frames.same(next, before)

		frames.release(last)
		last = next

		if settled {
			return last, false, nil
		}
	}

	return last, !changed, nil
}

// lastRead is the frame and lines of the last fast read of a region. The next
// read waits for a change from it, and reuses the lines if none comes.
type lastRead struct {
	mu     sync.Mutex
	region image.Rectangle
	frame  readFrame
	lines  [][]ports.TextPiece
	ok     bool
}

// recall returns what the last read of region left, if it was of region.
func (r *lastRead) recall(region image.Rectangle) (readFrame, [][]ports.TextPiece, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.ok || r.region != region {
		var zero readFrame

		return zero, nil, false
	}

	return retainFrame(r.frame), r.lines, true
}

// forget releases the held frame and clears everything.
func (r *lastRead) forget() {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.ok {
		releaseFrame(r.frame)
	}

	var zero readFrame

	r.region, r.frame, r.lines, r.ok = image.Rectangle{}, zero, nil, false
}

// remember stores frame and lines for region and releases the old frame.
func (r *lastRead) remember(region image.Rectangle, frame readFrame, lines [][]ports.TextPiece) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.ok {
		releaseFrame(r.frame)
	}

	r.region, r.frame, r.lines, r.ok = region, retainFrame(frame), lines, true
}
