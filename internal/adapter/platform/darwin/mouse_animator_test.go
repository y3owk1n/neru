//go:build darwin

package darwin

import (
	"context"
	"image"
	"sync"
	"testing"
	"time"

	"github.com/y3owk1n/neru/internal/domain/action"
)

// cursorRecorder is a fake window server. It records each posted move and
// returns the last one from pos(). Glides then compose across requests like a
// real cursor.
type cursorRecorder struct {
	mu     sync.Mutex
	posted []image.Point
	events [][2]uint32 // {eventType, button} per posted move
	start  image.Point
}

func (r *cursorRecorder) pos() image.Point {
	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.posted) > 0 {
		return r.posted[len(r.posted)-1]
	}

	return r.start
}

func (r *cursorRecorder) post(point image.Point, eventType, button uint32) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.posted = append(r.posted, point)
	r.events = append(r.events, [2]uint32{eventType, button})
}

func (r *cursorRecorder) last() (image.Point, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.posted) == 0 {
		return image.Point{}, false
	}

	return r.posted[len(r.posted)-1], true
}

func (r *cursorRecorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return len(r.posted)
}

func (r *cursorRecorder) postedEvents() [][2]uint32 {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([][2]uint32(nil), r.events...)
}

// workerAnimator returns an animator with a real worker, with cursor reads and
// move posts routed to rec.
func workerAnimator(rec *cursorRecorder) *smoothCursorAnimator {
	return newSmoothCursorAnimator(rec.pos, rec.post)
}

// testAnimator returns an animator with a request channel but no worker.
// submitLocked only queues and drops, so tests post no mouse events.
func testAnimator() *smoothCursorAnimator {
	animator := newSmoothCursorAnimator(
		func() image.Point { return image.Point{} },
		func(image.Point, uint32, uint32) {},
	)
	animator.reqCh = make(chan cursorRequest, 1)

	return animator
}

// submitForTest queues one target and returns the completion of the session it
// joined.
func (a *smoothCursorAnimator) submitForTest(end image.Point) *cursorAnimationDone {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.submitLocked(cursorRequest{end: end})

	return a.done
}

// animateForTest submits with explicit timing. animateTo reads max_duration and
// duration_per_pixel from config, and tests need the glide to outlive the
// requests that supersede it.
func (a *smoothCursorAnimator) animateForTest(
	end image.Point,
	steps, maxDuration int,
	durationPerPixel float64,
	eventType, button uint32,
) {
	a.submit(cursorRequest{
		end:              end,
		steps:            steps,
		eventType:        eventType,
		button:           button,
		maxDuration:      maxDuration,
		durationPerPixel: durationPerPixel,
	})
}

func TestCursorAnimator_FinishOrNext(t *testing.T) {
	animator := testAnimator()
	animator.stopCh = make(chan struct{})

	animator.submitForTest(image.Point{X: 10, Y: 10})

	newerEnd := image.Point{X: 20, Y: 20}
	done := animator.submitForTest(newerEnd)

	// A worker from a canceled session must leave this one alone.
	if _, ok := animator.finishOrNext(animator.reqCh, make(chan struct{})); ok {
		t.Fatal("a superseded worker was handed the current session's next target")
	}

	if got, pending := animator.pendingTarget(); !pending || got != newerEnd {
		t.Fatalf(
			"pendingTarget() = %v, %v after a stale finish, want %v, true",
			got,
			pending,
			newerEnd,
		)
	}

	select {
	case <-done.ch:
		t.Fatal("a superseded worker closed the current session's completion")
	default:
	}

	// The queued newer target continues the session.
	next, continued := animator.finishOrNext(animator.reqCh, animator.stopCh)
	if !continued || next.end != newerEnd {
		t.Fatalf(
			"finishOrNext() = %v, %v, want the queued target %v, true",
			next.end,
			continued,
			newerEnd,
		)
	}

	select {
	case <-done.ch:
		t.Fatal("the session completed while a newer target was still queued")
	default:
	}

	// Nothing left, so the session ends and waiters are released.
	if _, ok := animator.finishOrNext(animator.reqCh, animator.stopCh); ok {
		t.Fatal("finishOrNext() handed back a target on an empty queue")
	}

	select {
	case <-done.ch:
	default:
		t.Fatal("the session completion was not closed once the last target was reached")
	}

	if _, ok := animator.pendingTarget(); ok {
		t.Fatal("pendingTarget() still reports an animation after the session completed")
	}
}

func TestCursorAnimator_RelativeNoop(t *testing.T) {
	animator := testAnimator()

	end := image.Point{X: 10, Y: 10}
	animator.submitForTest(end)

	identity := func(p image.Point) image.Point { return p }
	animator.animateRelativeBy(image.Point{}, identity, 1, 50, 0, 0)

	clampToEnd := func(image.Point) image.Point { return end }
	animator.animateRelativeBy(image.Point{X: 5, Y: 0}, clampToEnd, 1, 50, 0, 0)

	select {
	case req := <-animator.reqCh:
		if req.end != end {
			t.Fatalf(
				"queued request end = %v, want the original %v (no-op moves must not resubmit)",
				req.end,
				end,
			)
		}
	default:
		t.Fatal("original request missing from queue after no-op moves")
	}

	select {
	case req := <-animator.reqCh:
		t.Fatalf("no-op move enqueued an extra request with end %v", req.end)
	default:
	}
}

// TestCursorAnimator_RelativeConcurrent is meant to run
// under -race.
func TestCursorAnimator_RelativeConcurrent(t *testing.T) {
	animator := testAnimator()

	// Seed a pending animation so each animateRelativeBy extends it and skips the
	// live cursor read.
	animator.submitForTest(image.Point{})

	const movers = 8

	const deltasPerMover = 50

	identity := func(p image.Point) image.Point { return p }

	var waitGroup sync.WaitGroup
	for range movers {
		waitGroup.Go(func() {
			for range deltasPerMover {
				animator.animateRelativeBy(image.Point{X: 1, Y: 0}, identity, 1, 1, 0, 0)
			}
		})
	}

	waitGroup.Wait()

	got, ok := animator.pendingTarget()
	if !ok {
		t.Fatal("pendingTarget() reported no animation after concurrent relative moves")
	}

	if want := movers * deltasPerMover; got.X != want {
		t.Fatalf("pending endpoint X = %d after %d concurrent unit deltas, want %d (lost deltas)",
			got.X, want, want)
	}
}

func TestCursorAnimator_TakePendingForSettle(t *testing.T) {
	animator := testAnimator()

	if _, ok := animator.takePendingForSettle(); ok {
		t.Fatal("takePendingForSettle() reported an animation on an idle animator")
	}

	end := image.Point{X: 30, Y: 40}
	generation := animator.currentGeneration()
	done := animator.submitForTest(end)

	got, ok := animator.takePendingForSettle()
	if !ok || got != end {
		t.Fatalf("takePendingForSettle() = %v, %v, want %v, true", got, ok, end)
	}

	if _, ok := animator.pendingTarget(); ok {
		t.Fatal("pendingTarget() still reports an animation after settle")
	}

	select {
	case <-done.ch:
	default:
		t.Fatal("settle did not release the animation's waiters")
	}

	if animator.postIfCurrent(generation, end, 0, 0) {
		t.Fatal("a step from the settled animation was still posted after settle")
	}

	animator.submitForTest(end)
	animator.stop()

	if _, ok := animator.pendingTarget(); ok {
		t.Fatal("pendingTarget() still reports an animation after stop()")
	}
}

// TestCursorAnimator_WaiterSuperseded mirrors
// TestAnimatorWaiterSuperseded in cursoranim.
func TestCursorAnimator_WaiterSuperseded(t *testing.T) {
	rec := &cursorRecorder{}

	// Slow the posts so the glide spans the follow-up submissions.
	slowPost := func(point image.Point, eventType, button uint32) {
		time.Sleep(2 * time.Millisecond)
		rec.post(point, eventType, button)
	}

	animator := newSmoothCursorAnimator(rec.pos, slowPost)
	defer animator.stop()

	final := image.Point{X: 900, Y: 900}

	// Start a long glide, then attach a waiter mid flight.
	animator.animateForTest(image.Point{X: 120, Y: 120}, 20, 400, 1.0, 0, 0)

	waitResult := make(chan error, 1)

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		waitResult <- animator.wait(ctx)
	}()

	// Supersede the target twice mid glide.
	time.Sleep(6 * time.Millisecond)
	animator.animateForTest(image.Point{X: 500, Y: 500}, 20, 400, 1.0, 0, 0)
	time.Sleep(6 * time.Millisecond)
	animator.animateForTest(final, 20, 400, 1.0, 0, 0)

	err := <-waitResult
	if err != nil {
		t.Fatalf("wait returned error: %v", err)
	}

	last, ok := rec.last()
	if !ok {
		t.Fatal("expected at least one move to be posted")
	}

	if last != final {
		t.Fatalf(
			"waiter released before reaching the superseding target: got %v want %v",
			last,
			final,
		)
	}
}

func TestCursorAnimator_WaitAfterSettled(t *testing.T) {
	rec := &cursorRecorder{}
	animator := workerAnimator(rec)

	defer animator.stop()

	target := image.Point{X: 60, Y: 40}
	animator.animateForTest(target, 6, 60, 0.1, 0, 0)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err := animator.wait(ctx)
	if err != nil {
		t.Fatalf("wait returned error: %v", err)
	}

	if last, ok := rec.last(); !ok || last != target {
		t.Fatalf("animation landed on %v, %v, want %v, true", last, ok, target)
	}

	// The session is over, so a late waiter must not block.
	lateCtx, lateCancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer lateCancel()

	lateErr := animator.wait(lateCtx)
	if lateErr != nil {
		t.Fatalf("wait on a settled animator returned error: %v", lateErr)
	}
}

func TestCursorAnimator_StopReleasesWaiter(t *testing.T) {
	rec := &cursorRecorder{}
	animator := workerAnimator(rec)

	// Long enough that the waiter attaches and stop() runs mid animation.
	animator.animateForTest(image.Point{X: 5000, Y: 5000}, 200, 5000, 5.0, 0, 0)

	waitResult := make(chan error, 1)

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		waitResult <- animator.wait(ctx)
	}()

	// The waiter must still be blocked here, or the release below proves nothing.
	select {
	case err := <-waitResult:
		t.Fatalf("wait returned %v while the animation was still in flight", err)
	case <-time.After(20 * time.Millisecond):
	}

	animator.stop()

	select {
	case err := <-waitResult:
		if err != nil {
			t.Fatalf("wait after stop returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("stop() did not release the blocked waiter")
	}

	settled := rec.count()

	time.Sleep(50 * time.Millisecond)

	if got := rec.count(); got != settled {
		t.Fatalf("%d step(s) posted after stop() returned, want none", got-settled)
	}
}

func TestCursorAnimator_DragEventType(t *testing.T) {
	rec := &cursorRecorder{}
	animator := workerAnimator(rec)

	defer animator.stop()

	// The pair MoveMouse passes while a button is held.
	drag := eventsForButton(action.ButtonRight)
	want := [2]uint32{uint32(drag.dragged), uint32(drag.button)}

	animator.animateForTest(image.Point{X: 90, Y: 90}, 6, 60, 0.5, want[0], want[1])

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err := animator.wait(ctx)
	if err != nil {
		t.Fatalf("wait returned error: %v", err)
	}

	events := rec.postedEvents()
	if len(events) == 0 {
		t.Fatal("expected at least one move to be posted")
	}

	for index, event := range events {
		if event != want {
			t.Fatalf(
				"step %d posted {eventType, button} = %v, want the drag pair %v",
				index,
				event,
				want,
			)
		}
	}
}
