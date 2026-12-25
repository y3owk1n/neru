//go:build darwin

package darwin

import (
	"image"
	"sync"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

// scrollChunk is one posted scroll and its modifiers.
type scrollChunk struct {
	deltaX, deltaY int
	modifiers      action.Modifiers
}

// scrollRecorder is a fake window server. It records each posted chunk for
// tests to total the distance.
type scrollRecorder struct {
	mu     sync.Mutex
	chunks []scrollChunk
}

func (r *scrollRecorder) pos() image.Point { return image.Point{X: 100, Y: 100} }

func (r *scrollRecorder) post(_ image.Point, deltaX, deltaY int, modifiers action.Modifiers) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.chunks = append(r.chunks, scrollChunk{deltaX: deltaX, deltaY: deltaY, modifiers: modifiers})
}

// traveledWith totals vertical distance posted with exactly modifiers.
func (r *scrollRecorder) traveledWith(modifiers action.Modifiers) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	var total int

	for _, chunk := range r.chunks {
		if chunk.modifiers == modifiers {
			total += chunk.deltaY
		}
	}

	return total
}

// traveled totals vertical distance posted with any modifiers.
func (r *scrollRecorder) traveled() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	var total int

	for _, chunk := range r.chunks {
		total += chunk.deltaY
	}

	return total
}

func (r *scrollRecorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return len(r.chunks)
}

// Shipped smooth_scroll defaults. The animation runs 180ms (max_duration) and
// held_repeat fires every 50ms, so most of each tick is unsent when the next
// arrives.
const (
	scrollTestSteps            = 20
	scrollTestMaxDuration      = 180
	scrollTestDurationPerPixel = 1.0
	scrollTestRepeatInterval   = 50 * time.Millisecond
	scrollTestHalfPage         = -500
)

// waitForScroll polls until condition holds, failing on timeout.
func waitForScroll(t *testing.T, condition func() bool) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)

	for time.Now().Before(deadline) {
		if condition() {
			return
		}

		time.Sleep(2 * time.Millisecond)
	}

	t.Fatal("the condition never held within 5s")
}

func TestScrollAnimator_HeldRepeatDistance(t *testing.T) {
	const ticks = 10

	rec := &scrollRecorder{}
	animator := newScrollAnimator(rec.pos, rec.post)

	t.Cleanup(animator.Stop)

	for range ticks {
		animator.Animate(
			0,
			scrollTestHalfPage,
			0,
			scrollTestSteps,
			scrollTestMaxDuration,
			scrollTestDurationPerPixel,
		)
		time.Sleep(scrollTestRepeatInterval)
	}

	want := ticks * scrollTestHalfPage

	// The last tick is still draining. Totals match only once it finishes.
	waitForScroll(t, func() bool { return rec.traveled() == want })

	if got := rec.traveled(); got != want {
		t.Errorf("%d held-repeat ticks traveled %d, want %d (the same %d discrete presses)",
			ticks, got, want, ticks)
	}
}

func TestScrollAnimator_ModifierChange(t *testing.T) {
	const (
		zoom  = -4000
		plain = -100
	)

	rec := &scrollRecorder{}
	animator := newScrollAnimator(rec.pos, rec.post)

	t.Cleanup(animator.Stop)

	// Long enough that the preempting request arrives mid animation.
	animator.Animate(0, zoom, action.ModCtrl, 40, 2000, 1.0)

	waitForScroll(t, func() bool { return rec.count() > 0 })

	animator.Animate(0, plain, 0, scrollTestSteps, scrollTestMaxDuration, 1.0)

	waitForScroll(t, func() bool { return rec.traveledWith(0) == plain })

	// Give the animator room to overpost before asserting.
	time.Sleep(50 * time.Millisecond)

	if got := rec.traveledWith(0); got != plain {
		t.Errorf("the unmodified scroll traveled %d, want exactly %d — "+
			"the canceled zoom's remainder leaked into it", got, plain)
	}

	if got := rec.traveledWith(action.ModCtrl); got == zoom {
		t.Errorf("the zoom traveled its full %d; the plain scroll was supposed to cancel it", got)
	}
}
