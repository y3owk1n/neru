package cursoranim

import (
	"context"
	"image"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/domain/motion"
)

// recorder captures injected moves so tests can check the glide path and
// landing point without a display server.
type recorder struct {
	mu    sync.Mutex
	moves []image.Point
	start image.Point
}

func (r *recorder) pos() image.Point {
	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.moves) > 0 {
		return r.moves[len(r.moves)-1]
	}

	return r.start
}

func (r *recorder) move(p image.Point) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.moves = append(r.moves, p)

	return nil
}

func (r *recorder) last() (image.Point, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.moves) == 0 {
		return image.Point{}, false
	}

	return r.moves[len(r.moves)-1], true
}

func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return len(r.moves)
}

func TestAnimatorLandsOnTarget(t *testing.T) {
	t.Parallel()

	rec := &recorder{start: image.Point{X: 0, Y: 0}}
	animator := New(rec.pos, rec.move)

	target := image.Point{X: 300, Y: 200}
	animator.AnimateTo(target, 8, 60, 0.1)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err := animator.Wait(ctx)
	if err != nil {
		t.Fatalf("wait returned error: %v", err)
	}

	last, ok := rec.last()
	if !ok {
		t.Fatal("expected at least one move to be injected")
	}

	if last != target {
		t.Fatalf("cursor did not land on target: got %v want %v", last, target)
	}

	if rec.count() < 2 {
		t.Fatalf("expected a stepped glide (>=2 moves), got %d", rec.count())
	}
}

func TestAnimatorMinDuration(t *testing.T) {
	t.Parallel()

	wantSteps := motion.MinCursorAnimationDuration / MinStepDelay

	rec := &recorder{}
	animator := New(rec.pos, rec.move)

	animator.AnimateRelativeBy(
		image.Point{X: 4 * wantSteps, Y: 0},
		func(point image.Point) image.Point { return point },
		wantSteps*100,
		1,
	)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := animator.Wait(ctx)
	if err != nil {
		t.Fatalf("wait returned error: %v", err)
	}

	if got := rec.count(); got != wantSteps {
		t.Fatalf(
			"injected %d steps for a below-floor animation, want %d "+
				"(motion.MinCursorAnimationDuration / MinStepDelay)",
			got,
			wantSteps,
		)
	}
}

// durationPerPixel is per point, so at scale 2 a jump takes half as long. A
// fixed duration stays. Steps are capped at one per MinStepDelay, so the step
// count is the duration.
func TestNewScaled(t *testing.T) {
	t.Parallel()

	double := func(image.Point) float64 { return 2 }
	unknown := func(image.Point) float64 { return 0 }
	// 200% only on the target's display, as on Windows with two DPIs.
	doubleAtTarget := func(point image.Point) float64 {
		if point == (image.Point{X: 200}) {
			return 2
		}

		return 1
	}
	jump := func(animator *Animator) {
		// 200 px at 0.2 ms per point is 40 ms unscaled.
		animator.AnimateTo(image.Point{X: 200}, 1000, 1000, 0.2)
	}

	tests := []struct {
		name      string
		scale     func(image.Point) float64
		move      func(*Animator)
		wantSteps int
	}{
		{name: "unscaled", scale: nil, move: jump, wantSteps: 40},
		{name: "200%", scale: double, move: jump, wantSteps: 20},
		{name: "unknown scale", scale: unknown, move: jump, wantSteps: 40},
		{name: "scale at the target", scale: doubleAtTarget, move: jump, wantSteps: 20},
		{
			name:  "fixed relative duration at 200%",
			scale: double,
			move: func(animator *Animator) {
				animator.AnimateRelativeBy(
					image.Point{X: 200},
					func(point image.Point) image.Point { return point },
					1000,
					40,
				)
			},
			wantSteps: 40,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			rec := &recorder{}
			animator := NewScaled(rec.pos, rec.move, test.scale)
			test.move(animator)

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			err := animator.Wait(ctx)
			if err != nil {
				t.Fatalf("wait returned error: %v", err)
			}

			if got := rec.count(); got != test.wantSteps {
				t.Fatalf("injected %d steps, want %d", got, test.wantSteps)
			}
		})
	}
}

func TestAnimatorCoalesces(t *testing.T) {
	t.Parallel()

	rec := &recorder{start: image.Point{X: 0, Y: 0}}
	animator := New(rec.pos, rec.move)

	// Fire several requests in a row. Only the last target may win.
	animator.AnimateTo(image.Point{X: 100, Y: 100}, 10, 80, 0.5)
	animator.AnimateTo(image.Point{X: 500, Y: 50}, 10, 80, 0.5)
	final := image.Point{X: 640, Y: 480}
	animator.AnimateTo(final, 10, 80, 0.5)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	err := animator.Wait(ctx)
	if err != nil {
		t.Fatalf("wait returned error: %v", err)
	}

	last, ok := rec.last()
	if !ok {
		t.Fatal("expected at least one move to be injected")
	}

	if last != final {
		t.Fatalf("coalesced animation landed on %v, want latest target %v", last, final)
	}
}

func TestAnimatorWaitIdle(t *testing.T) {
	t.Parallel()

	rec := &recorder{}
	animator := New(rec.pos, rec.move)

	// No animation started, so wait returns immediately.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	err := animator.Wait(ctx)
	if err != nil {
		t.Fatalf("wait on idle animator returned error: %v", err)
	}

	if rec.count() != 0 {
		t.Fatalf("idle animator injected %d moves, want 0", rec.count())
	}
}

func TestAnimatorWaiterSuperseded(t *testing.T) {
	t.Parallel()

	// Slow the moves so the animation spans the follow-up enqueues.
	rec := &recorder{start: image.Point{X: 0, Y: 0}}
	slowMove := func(p image.Point) error {
		time.Sleep(2 * time.Millisecond)

		return rec.move(p)
	}

	animator := New(rec.pos, slowMove)

	final := image.Point{X: 900, Y: 900}

	// Start a long first animation, then attach a waiter mid-flight.
	animator.AnimateTo(image.Point{X: 120, Y: 120}, 20, 400, 1.0)

	waitResult := make(chan error, 1)

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		waitResult <- animator.Wait(ctx)
	}()

	// Supersede the target twice while the session is still animating.
	time.Sleep(6 * time.Millisecond)
	animator.AnimateTo(image.Point{X: 500, Y: 500}, 20, 400, 1.0)
	time.Sleep(6 * time.Millisecond)
	animator.AnimateTo(final, 20, 400, 1.0)

	err := <-waitResult
	if err != nil {
		t.Fatalf("wait returned error: %v", err)
	}

	last, ok := rec.last()
	if !ok {
		t.Fatal("expected at least one move to be injected")
	}

	if last != final {
		t.Fatalf(
			"waiter released before reaching the superseding target: got %v want %v",
			last,
			final,
		)
	}
}

func TestAnimatorMoveFailure(t *testing.T) {
	t.Parallel()

	failingMove := func(_ image.Point) error {
		return context.DeadlineExceeded // any non-nil error
	}
	pos := func() image.Point {
		return image.Point{}
	}

	animator := New(pos, failingMove)
	animator.AnimateTo(image.Point{X: 400, Y: 400}, 8, 60, 0.1)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err := animator.Wait(ctx)
	if err != nil {
		t.Fatalf("smooth-move failure must not surface through wait: got %v", err)
	}
}

func TestAnimatorStopFencesStep(t *testing.T) {
	t.Parallel()

	entered := make(chan struct{}, 1)
	release := make(chan struct{})

	var moveActive atomic.Bool

	blockingMove := func(_ image.Point) error {
		moveActive.Store(true)

		select {
		case entered <- struct{}{}:
		default:
		}

		<-release
		moveActive.Store(false)

		return nil
	}
	pos := func() image.Point {
		return image.Point{}
	}

	animator := New(pos, blockingMove)
	animator.AnimateTo(image.Point{X: 100, Y: 100}, 10, 200, 1.0)

	<-entered // a backend step is now in flight, blocked in blockingMove

	stopReturned := make(chan struct{})

	go func() {
		animator.Stop()
		close(stopReturned)
	}()

	// Stop must not return while the step is mid-injection.
	select {
	case <-stopReturned:
		t.Fatal("stop returned while a backend move was in flight")
	case <-time.After(50 * time.Millisecond):
	}

	if !moveActive.Load() {
		t.Fatal("expected the in-flight step to still be active")
	}

	close(release) // let the in-flight step finish

	select {
	case <-stopReturned:
	case <-time.After(2 * time.Second):
		t.Fatal("stop did not return after the in-flight step completed")
	}
}

// TestAnimatorConcurrentStop is for -race. It passes if nothing deadlocks.
func TestAnimatorConcurrentStop(t *testing.T) {
	t.Parallel()

	rec := &recorder{}
	animator := New(rec.pos, rec.move)

	var waitGroup sync.WaitGroup

	for index := range 200 {
		waitGroup.Add(2)

		go func() {
			defer waitGroup.Done()

			animator.AnimateTo(image.Point{X: index, Y: index}, 6, 40, 0.2)

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()

			err := animator.Wait(ctx)
			if err != nil {
				t.Errorf("wait blocked or errored during concurrent stop: %v", err)
			}
		}()

		go func() {
			defer waitGroup.Done()

			animator.Stop()
		}()
	}

	waitGroup.Wait()
}

func TestAnimatorStopReleasesWaiter(t *testing.T) {
	t.Parallel()

	rec := &recorder{start: image.Point{X: 0, Y: 0}}
	animator := New(rec.pos, rec.move)

	// Long enough that the waiter attaches and Stop runs mid-flight.
	animator.AnimateTo(image.Point{X: 5000, Y: 5000}, 200, 5000, 5.0)

	waitResult := make(chan error, 1)

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		waitResult <- animator.Wait(ctx)
	}()

	// Still running, so the waiter must still be blocked. Otherwise the
	// release below proves nothing.
	select {
	case err := <-waitResult:
		t.Fatalf("wait returned %v while the animation was still in flight", err)
	case <-time.After(20 * time.Millisecond):
	}

	animator.Stop()

	select {
	case err := <-waitResult:
		if err != nil {
			t.Fatalf("wait after stop returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Stop did not release the blocked waiter")
	}

	settled := rec.count()

	time.Sleep(50 * time.Millisecond)

	if got := rec.count(); got != settled {
		t.Fatalf("%d step(s) landed after Stop returned, want none", got-settled)
	}
}

// identityClamp passes points through unchanged, for tests that exercise
// relative animation away from screen edges.
func identityClamp(p image.Point) image.Point { return p }

func TestAnimatorRelativeExact(t *testing.T) {
	t.Parallel()

	start := image.Point{X: 7, Y: 9}
	rec := &recorder{start: start}
	animator := New(rec.pos, rec.move)

	delta := image.Point{X: 35, Y: -20}
	animator.AnimateRelativeBy(delta, identityClamp, 5, 30)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err := animator.Wait(ctx)
	if err != nil {
		t.Fatalf("wait returned error: %v", err)
	}

	last, ok := rec.last()
	if !ok {
		t.Fatal("expected at least one move to be injected")
	}

	if want := start.Add(delta); last != want {
		t.Fatalf("relative move landed on %v, want %v", last, want)
	}

	if rec.count() < 2 {
		t.Fatalf("expected a stepped glide (>=2 moves), got %d", rec.count())
	}
}

func TestAnimatorRelativeExtends(t *testing.T) {
	t.Parallel()

	rec := &recorder{}
	animator := New(rec.pos, rec.move)

	// Long durations keep both deltas in one pending session.
	animator.AnimateRelativeBy(image.Point{X: 10, Y: 0}, identityClamp, 10, 5000)
	animator.AnimateRelativeBy(image.Point{X: 15, Y: 5}, identityClamp, 10, 5000)

	want := image.Point{X: 25, Y: 5}

	if got, pending := animator.pendingTarget(); !pending || got != want {
		t.Fatalf("pendingTarget() = %v, %v after two deltas, want %v, true", got, pending, want)
	}

	animator.Settle()

	if last, moved := rec.last(); !moved || last != want {
		t.Fatalf("Settle warped to %v, %v, want %v, true", last, moved, want)
	}

	if _, pending := animator.pendingTarget(); pending {
		t.Fatal("pendingTarget() still reports an animation after Settle")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	err := animator.Wait(ctx)
	if err != nil {
		t.Fatalf("wait after settle returned error: %v", err)
	}

	animator.AnimateRelativeBy(image.Point{X: 100, Y: 0}, identityClamp, 10, 5000)
	animator.Stop()

	base := rec.pos()

	animator.AnimateRelativeBy(image.Point{X: 1, Y: 0}, identityClamp, 10, 5000)

	defer animator.Stop()

	if got, _ := animator.pendingTarget(); got != base.Add(image.Point{X: 1, Y: 0}) {
		t.Fatalf(
			"after Stop, a delta of 1 extended to %v, want it based on the cursor at %v",
			got,
			base,
		)
	}
}

func TestAnimatorRelativeNoop(t *testing.T) {
	t.Parallel()

	rec := &recorder{}

	var samples atomic.Int32

	pos := func() image.Point {
		samples.Add(1)

		return rec.pos()
	}
	animator := New(pos, rec.move)

	defer animator.Stop()

	end := image.Point{X: 50, Y: 0}
	animator.AnimateRelativeBy(end, identityClamp, 10, 5000)

	// One sample is the relative base, the second is the worker's start.
	deadline := time.Now().Add(2 * time.Second)
	for samples.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}

	if got := samples.Load(); got != 2 {
		t.Fatalf("cursor sampled %d times before the no-op, want 2", got)
	}

	// Clamp everything back to the pending endpoint, as a screen edge would.
	animator.AnimateRelativeBy(image.Point{X: 100, Y: 0}, func(image.Point) image.Point {
		return end
	}, 10, 5000)

	time.Sleep(50 * time.Millisecond)

	if got := samples.Load(); got != 2 {
		t.Fatalf("clamped no-op restarted the animation (%d cursor samples, want 2)", got)
	}

	got, ok := animator.pendingTarget()
	if !ok || got != end {
		t.Fatalf("pendingTarget() = %v, %v after clamped no-op, want %v, true", got, ok, end)
	}
}

func TestAnimatorRelativeConcurrent(t *testing.T) {
	t.Parallel()

	rec := &recorder{}
	animator := New(rec.pos, rec.move)

	const movers = 8

	const deltasPerMover = 25

	var waitGroup sync.WaitGroup
	for range movers {
		waitGroup.Go(func() {
			for range deltasPerMover {
				animator.AnimateRelativeBy(image.Point{X: 1, Y: 0}, identityClamp, 2, 1)
			}
		})
	}

	waitGroup.Wait()

	animator.Settle()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err := animator.Wait(ctx)
	if err != nil {
		t.Fatalf("wait returned error: %v", err)
	}

	last, ok := rec.last()
	if !ok {
		t.Fatal("expected moves to be injected")
	}

	if want := movers * deltasPerMover; last.X != want {
		t.Fatalf("final X = %d after %d concurrent unit deltas, want %d (lost deltas)",
			last.X, want, want)
	}
}

func TestAnimatorSettle(t *testing.T) {
	t.Parallel()

	rec := &recorder{}
	animator := New(rec.pos, rec.move)

	animator.Settle()

	if rec.count() != 0 {
		t.Fatal("settle moved the cursor with no animation in flight")
	}

	target := image.Point{X: 5000, Y: 5000}
	animator.AnimateTo(target, 200, 5000, 5.0)

	time.Sleep(20 * time.Millisecond)
	animator.Settle()

	if got, ok := rec.last(); !ok || got != target {
		t.Fatalf("settle left the cursor at %v, want %v", got, target)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	err := animator.Wait(ctx)
	if err != nil {
		t.Fatalf("Wait after settle returned %v", err)
	}

	settled := rec.count()

	time.Sleep(50 * time.Millisecond)

	if got := rec.count(); got != settled {
		t.Fatalf("%d step(s) injected after settle, want none", got-settled)
	}
}
