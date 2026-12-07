//go:build darwin

package darwin

import (
	"image"
	"sync"
	"testing"
	"time"

	"github.com/y3owk1n/neru/internal/domain/action"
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

	t.Cleanup(animator.stop)

	for range ticks {
		animator.animate(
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

func TestScrollAnimator_BoundedBacklog(t *testing.T) {
	const (
		ticks = 15
		// Steady state is about 0.6 of a tick's delta here. Four ticks absorbs jitter,
		// and an uncomposed backlog, growing about 0.4 a tick, still crosses it.
		maxBacklog = 4 * -scrollTestHalfPage
	)

	rec := &scrollRecorder{}
	animator := newScrollAnimator(rec.pos, rec.post)

	t.Cleanup(animator.stop)

	for tick := 1; tick <= ticks; tick++ {
		animator.animate(
			0,
			scrollTestHalfPage,
			0,
			scrollTestSteps,
			scrollTestMaxDuration,
			scrollTestDurationPerPixel,
		)
		time.Sleep(scrollTestRepeatInterval)

		backlog := -(tick*scrollTestHalfPage - rec.traveled())
		if backlog > maxBacklog {
			t.Fatalf("after %d ticks %d pixels are still undelivered, more than the %d ceiling: "+
				"the backlog is not converging", tick, backlog, maxBacklog)
		}
	}
}

func TestScrollAnimator_ModifierChange(t *testing.T) {
	const (
		zoom  = -4000
		plain = -100
	)

	rec := &scrollRecorder{}
	animator := newScrollAnimator(rec.pos, rec.post)

	t.Cleanup(animator.stop)

	// Long enough that the preempting request arrives mid animation.
	animator.animate(0, zoom, action.ModCtrl, 40, 2000, 1.0)

	waitForScroll(t, func() bool { return rec.count() > 0 })

	animator.animate(0, plain, 0, scrollTestSteps, scrollTestMaxDuration, 1.0)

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

func TestScrollAnimator_Reversal(t *testing.T) {
	const stride = 600

	rec := &scrollRecorder{}
	animator := newScrollAnimator(rec.pos, rec.post)

	t.Cleanup(animator.stop)

	// Long enough that the reversal arrives mid animation.
	animator.animate(0, -stride, 0, 40, 2000, 1.0)

	waitForScroll(t, func() bool { return rec.count() > 0 })

	if got := rec.traveled(); got >= 0 {
		t.Fatalf("the first animation traveled %d before the reversal, want some downward travel",
			got)
	}

	animator.animate(0, stride, 0, 40, 2000, 1.0)

	waitForScroll(t, func() bool { return rec.traveled() == 0 })

	// Give the animator room to overshoot before trusting the zero.
	time.Sleep(80 * time.Millisecond)

	if got := rec.traveled(); got != 0 {
		t.Errorf("a scroll of -%d reversed by +%d netted %d, want 0", stride, stride, got)
	}
}

func TestScrollAnimator_EnqueueLocked(t *testing.T) {
	tests := []struct {
		name      string
		queuedMod action.Modifiers
		nextMod   action.Modifiers
		wantY     int
	}{
		{name: "same modifiers compose", queuedMod: 0, nextMod: 0, wantY: -80},
		{
			name: "same non-zero modifiers compose", queuedMod: action.ModCtrl,
			nextMod: action.ModCtrl, wantY: -80,
		},
		{name: "different modifiers replace", queuedMod: action.ModCtrl, nextMod: 0, wantY: -50},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// No worker reads the channel, so nothing posts.
			animator := newScrollAnimator(
				func() image.Point { return image.Point{} },
				func(image.Point, int, int, action.Modifiers) {},
			)
			animator.reqCh = make(chan scrollRequest, 1)

			animator.enqueueLocked(scrollRequest{deltaY: -30, modifiers: test.queuedMod})
			animator.enqueueLocked(scrollRequest{deltaY: -50, modifiers: test.nextMod})

			select {
			case got := <-animator.reqCh:
				if got.deltaY != test.wantY {
					t.Errorf("queued request deltaY = %d, want %d", got.deltaY, test.wantY)
				}

				if got.modifiers != test.nextMod {
					t.Errorf("queued request modifiers = %v, want the preempting %v",
						got.modifiers, test.nextMod)
				}
			default:
				t.Fatal("nothing was queued")
			}

			select {
			case extra := <-animator.reqCh:
				t.Fatalf("a second request (%d) survived the coalesce", extra.deltaY)
			default:
			}
		})
	}
}
