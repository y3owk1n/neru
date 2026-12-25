//go:build linux

package linux

import (
	"context"
	"image"
	"sync"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/cursoranim"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/motion"
)

// deltaRecorder captures the motions a drain injects, so tests check exactness
// without a compositor.
type deltaRecorder struct {
	mu     sync.Mutex
	deltas []image.Point
}

func (r *deltaRecorder) moveBy(d image.Point) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.deltas = append(r.deltas, d)

	return nil
}

func (r *deltaRecorder) sum() image.Point {
	r.mu.Lock()
	defer r.mu.Unlock()

	var total image.Point
	for _, d := range r.deltas {
		total = total.Add(d)
	}

	return total
}

func (r *deltaRecorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return len(r.deltas)
}

func TestRelativeCursorAnimatorDrains(t *testing.T) {
	t.Parallel()

	rec := &deltaRecorder{}
	animator := newRelativeCursorAnimator(rec.moveBy)

	delta := image.Point{X: 37, Y: -23}
	animator.addDelta(delta, 5, 30)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err := animator.wait(ctx)
	if err != nil {
		t.Fatalf("wait returned error: %v", err)
	}

	if got := rec.sum(); got != delta {
		t.Fatalf("drained %v, want exactly %v", got, delta)
	}

	if rec.count() < 2 {
		t.Fatalf("expected a chunked drain (>=2 motions), got %d", rec.count())
	}
}

func TestRelativeCursorAnimatorMinDuration(t *testing.T) {
	t.Parallel()

	wantChunks := motion.MinCursorAnimationDuration / cursoranim.MinStepDelay

	rec := &deltaRecorder{}
	animator := newRelativeCursorAnimator(rec.moveBy)

	// Each chunk is at least one pixel. A zero chunk posts nothing and
	// undercounts.
	delta := image.Point{X: 10 * wantChunks, Y: 0}
	animator.addDelta(delta, wantChunks*100, 1)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := animator.wait(ctx)
	if err != nil {
		t.Fatalf("wait returned error: %v", err)
	}

	if got := rec.count(); got != wantChunks {
		t.Fatalf(
			"posted %d chunks for a below-floor drain, want %d "+
				"(motion.MinCursorAnimationDuration / cursoranim.MinStepDelay)",
			got,
			wantChunks,
		)
	}
}

func TestRelativeCursorAnimatorConcurrent(t *testing.T) {
	t.Parallel()

	rec := &deltaRecorder{}
	animator := newRelativeCursorAnimator(rec.moveBy)

	const movers = 8

	const deltasPerMover = 25

	var waitGroup sync.WaitGroup
	for range movers {
		waitGroup.Go(func() {
			for range deltasPerMover {
				animator.addDelta(image.Point{X: 1, Y: 0}, 2, 1)
			}
		})
	}

	waitGroup.Wait()

	// Flush what's still draining. Then all of it must have arrived.
	animator.settle()

	if want := (image.Point{X: movers * deltasPerMover}); rec.sum() != want {
		t.Fatalf("drained %v after concurrent deltas, want %v (lost deltas)", rec.sum(), want)
	}
}

func TestRelativeCursorAnimatorSettle(t *testing.T) {
	t.Parallel()

	rec := &deltaRecorder{}
	animator := newRelativeCursorAnimator(rec.moveBy)

	// Slow drain so most of the delta is pending at settle.
	delta := image.Point{X: 100, Y: 60}
	animator.addDelta(delta, 10, 10000)

	animator.settle()

	if got := rec.sum(); got != delta {
		t.Fatalf("settle() flushed to %v, want exactly %v", got, delta)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	err := animator.wait(ctx)
	if err != nil {
		t.Fatalf("wait after settle returned error: %v", err)
	}
}

func TestRelativeCursorAnimatorStop(t *testing.T) {
	t.Parallel()

	rec := &deltaRecorder{}
	animator := newRelativeCursorAnimator(rec.moveBy)

	total := image.Point{X: 100, Y: 0}
	animator.addDelta(total, 10, 10000)

	animator.stop()

	if got := rec.sum(); got.X >= total.X {
		t.Fatalf("stop() flushed the full delta (%v); the remainder must be discarded", got)
	}

	posted := rec.count()

	time.Sleep(50 * time.Millisecond)

	if rec.count() != posted {
		t.Fatalf("chunks kept landing after stop(): %d -> %d", posted, rec.count())
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	err := animator.wait(ctx)
	if err != nil {
		t.Fatalf("wait after stop returned error: %v", err)
	}
}

func TestRelativeCursorAnimatorWaitIdle(t *testing.T) {
	t.Parallel()

	animator := newRelativeCursorAnimator((&deltaRecorder{}).moveBy)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	err := animator.wait(ctx)
	if err != nil {
		t.Fatalf("wait with no drain returned error: %v", err)
	}
}

// smoothOn enables smooth cursor at default tuning for the animated MoveCursorBy
// tests.
func smoothOn() (motion.Animation, bool) {
	return motion.Animation{Cursor: motion.SmoothCursor{
		MoveMouseEnabled:         true,
		Steps:                    10,
		MaxDuration:              200,
		DurationPerPixel:         0.1,
		RelativeMovementDuration: 50,
	}}, true
}

func TestMoveCursorBySmoothStubError(t *testing.T) {
	if nativeBackendsCompiledIn {
		t.Skip("only meaningful on CGO-off builds, where the wlroots injector is the loud stub")
	}

	// No t.Parallel. This mutates the global config provider.
	SetAnimationSource(smoothOn)
	defer SetAnimationSource(nil)

	adapter := NewSystemAdapter(backendWaylandWlroots)

	handled, err := adapter.MoveCursorBy(context.Background(), image.Point{X: 5, Y: 0})
	if !handled {
		t.Fatal("MoveCursorBy on wlroots reported handled == false")
	}

	if !derrors.IsNotSupported(err) {
		t.Errorf("MoveCursorBy returned %v (code %q), want CodeNotSupported",
			err, derrors.GetCode(err))
	}
}

// failingMover fails every motion, like a lost virtual pointer or dropped
// compositor client.
func failingMover(image.Point) error {
	return derrors.New(derrors.CodeActionFailed, "virtual pointer lost")
}

func TestRelativeCursorAnimatorInjectFail(t *testing.T) {
	t.Parallel()

	animator := newRelativeCursorAnimator(failingMover)

	animator.addDelta(image.Point{X: 40, Y: 0}, 4, 20)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err := animator.wait(ctx)
	if err != nil {
		t.Fatalf("wait returned error: %v (drain must end, not livelock, on a broken backend)", err)
	}

	if !animator.injectionFailurePending() {
		t.Fatal("injectionFailurePending() = false after a failed native motion")
	}

	if !animator.injectionFailurePending() {
		t.Fatal("injectionFailurePending() must stay set until recovery is proven")
	}

	animator.clearInjectionFailure()

	if animator.injectionFailurePending() {
		t.Fatal("injectionFailurePending() still set after clearInjectionFailure()")
	}
}

func TestRelativeCursorAnimatorFlushFail(t *testing.T) {
	t.Parallel()

	animator := newRelativeCursorAnimator(failingMover)

	// Slow drain so the remainder is pending at settle.
	animator.addDelta(image.Point{X: 100, Y: 0}, 10, 10000)

	animator.settle()

	if !animator.injectionFailurePending() {
		t.Fatal("injectionFailurePending() = false after a failed settle flush")
	}
}
