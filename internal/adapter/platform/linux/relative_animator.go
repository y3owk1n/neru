//go:build linux

package linux

import (
	"context"
	"image"
	"math"
	"sync"
	"time"

	"github.com/y3owk1n/neru/internal/adapter/platform/cursoranim"
	"github.com/y3owk1n/neru/internal/domain/motion"
)

// relativeCursorAnimator animates relative moves on backends that only trust
// native deltas (wlroots has no reliable cursor query). It never reads a
// position. The delta drains in integer chunks that sum exactly to the total.
//
// A delta arriving mid drain joins the remainder and restarts the schedule, so
// held key repeat loses nothing. Completion is per session, as in
// cursoranim.Animator.
//
// Moves report success before the motion finishes. A failed injection drops
// the rest of that gesture and sets injectionFailed, and moves use the loud
// direct path until one succeeds.
type relativeCursorAnimator struct {
	moveBy func(image.Point) error

	mu        sync.Mutex
	remaining image.Point // delta not yet posted
	stepsLeft int
	stepDelay time.Duration
	running   bool
	stopCh    chan struct{}
	done      *cursoranim.Done // session completion, nil until the first session

	// injectionFailed is set when a native motion fails after the move already
	// reported success. The caller then uses the loud direct path.
	injectionFailed bool

	// injectSem serializes injection and fences stop and settle, as in
	// cursoranim.Animator.
	injectSem chan struct{}
}

func newRelativeCursorAnimator(moveBy func(image.Point) error) *relativeCursorAnimator {
	return &relativeCursorAnimator{
		moveBy:    moveBy,
		injectSem: make(chan struct{}, 1),
	}
}

// addDelta adds delta to the drain, starting one if idle, and restarts the
// schedule over durationMs in at most steps chunks.
func (a *relativeCursorAnimator) addDelta(delta image.Point, steps, durationMs int) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.remaining = a.remaining.Add(delta)
	if a.remaining == (image.Point{}) && !a.running {
		return
	}

	duration := float64(durationMs)
	if duration < motion.MinCursorAnimationDuration {
		duration = motion.MinCursorAnimationDuration
	}

	actualSteps := steps
	if actualSteps <= 0 {
		actualSteps = cursoranim.DefaultSteps
	}

	maxSteps := max(int(duration/float64(cursoranim.MinStepDelay)), 1)
	if actualSteps > maxSteps {
		actualSteps = maxSteps
	}

	a.stepsLeft = actualSteps
	stepDelayMs := max(int(math.Round(duration/float64(actualSteps))), cursoranim.MinStepDelay)
	a.stepDelay = time.Duration(stepDelayMs) * time.Millisecond

	if !a.running {
		a.running = true
		a.done = cursoranim.NewDone()
		a.stopCh = make(chan struct{})

		go a.run(a.stopCh)
	}
}

// run drains one chunk per tick, then ends the session. State is re-read
// under a.mu each tick, so new deltas join the next chunk.
func (a *relativeCursorAnimator) run(stopCh chan struct{}) {
	timer := time.NewTimer(time.Hour)

	cursoranim.StopAndDrainTimer(timer)
	defer timer.Stop()

	for {
		chunk, delay, ok := a.nextChunk(stopCh)
		if !ok {
			return
		}

		if chunk != (image.Point{}) && !a.stepChunk(chunk, stopCh) {
			return
		}

		timer.Reset(delay)

		select {
		case <-stopCh:
			cursoranim.StopAndDrainTimer(timer)

			return
		case <-timer.C:
		}
	}
}

// nextChunk takes the next integer chunk off the remainder under a.mu. It
// returns false if this worker was replaced (stopCh changed) or the drain is
// done, and in the latter case ends the session. a.done stays closed so a late
// WaitForCursorIdle sees idle.
func (a *relativeCursorAnimator) nextChunk(
	stopCh chan struct{},
) (image.Point, time.Duration, bool) {
	a.mu.Lock()

	if a.stopCh != stopCh {
		a.mu.Unlock()

		return image.Point{}, 0, false
	}

	if a.remaining == (image.Point{}) {
		done := a.done
		a.running = false
		a.stopCh = nil
		a.mu.Unlock()

		done.Close()

		return image.Point{}, 0, false
	}

	chunk := image.Point{
		X: a.remaining.X / a.stepsLeft,
		Y: a.remaining.Y / a.stepsLeft,
	}
	if a.stepsLeft <= 1 {
		chunk = a.remaining
	}

	if a.stepsLeft > 1 {
		a.stepsLeft--
	}

	delay := a.stepDelay
	a.mu.Unlock()

	return chunk, delay, true
}

// stepChunk posts one relative motion under injectSem, or skips it if stopCh
// is closed. The chunk is clamped to remaining at post time and deducted after
// posting, so posted plus remaining always equals the total. A canceled chunk
// was never deducted, so settle flushes it. Lock order is injectSem then mu.
func (a *relativeCursorAnimator) stepChunk(chunk image.Point, stopCh <-chan struct{}) bool {
	a.injectSem <- struct{}{}
	defer func() { <-a.injectSem }()

	select {
	case <-stopCh:
		return false
	default:
	}

	a.mu.Lock()
	chunk = image.Point{
		X: clampTowardZero(chunk.X, a.remaining.X),
		Y: clampTowardZero(chunk.Y, a.remaining.Y),
	}
	a.mu.Unlock()

	if chunk == (image.Point{}) {
		return true
	}

	err := a.moveBy(chunk)
	if err != nil {
		// Retrying would livelock the drain. Drop the gesture and flag it.
		a.mu.Lock()
		a.remaining = image.Point{}
		a.injectionFailed = true
		a.mu.Unlock()

		return true
	}

	a.mu.Lock()
	a.remaining = a.remaining.Sub(chunk)
	a.mu.Unlock()

	return true
}

// injectionFailurePending reports whether a native motion failed with no
// success since. While true, callers use the loud direct path so errors
// surface.
func (a *relativeCursorAnimator) injectionFailurePending() bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.injectionFailed
}

// clearInjectionFailure re-enables animation. Call it only after a direct
// native motion succeeded.
func (a *relativeCursorAnimator) clearInjectionFailure() {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.injectionFailed = false
}

// clampTowardZero limits step to the part of remaining with the same sign, so
// a chunk never overshoots, even after opposite deltas flipped the remainder.
func clampTowardZero(step, remaining int) int {
	if remaining >= 0 {
		return min(max(step, 0), remaining)
	}

	return max(min(step, 0), remaining)
}

// settle cancels the drain and posts the remainder as one motion. An action
// mid drain then goes where the user aimed. It reads remaining only after
// taking injectSem, so each delta posts once.
func (a *relativeCursorAnimator) settle() {
	done := a.detachWorker()
	done.Close()

	a.injectSem <- struct{}{}

	a.mu.Lock()
	remainder := a.remaining
	a.remaining = image.Point{}
	a.mu.Unlock()

	if remainder != (image.Point{}) {
		err := a.moveBy(remainder)
		if err != nil {
			a.mu.Lock()
			a.injectionFailed = true
			a.mu.Unlock()
		}
	}

	<-a.injectSem
}

// stop cancels the drain and discards the remainder, for an absolute move
// that replaces it. Like settle, it zeroes remaining only after taking
// injectSem.
func (a *relativeCursorAnimator) stop() {
	done := a.detachWorker()
	done.Close()

	a.injectSem <- struct{}{}

	a.mu.Lock()
	a.remaining = image.Point{}
	a.mu.Unlock()

	<-a.injectSem
}

// detachWorker cancels the worker and returns the session completion to
// close. Nil (safe to close) if no session ran.
func (a *relativeCursorAnimator) detachWorker() *cursoranim.Done {
	a.mu.Lock()
	defer a.mu.Unlock()

	done := a.done
	stopCh := a.stopCh
	a.stopCh = nil
	a.running = false

	if stopCh != nil {
		close(stopCh)
	}

	return done
}

// wait blocks until the drain finishes or ctx is done. Returns at once if no
// drain has run.
func (a *relativeCursorAnimator) wait(ctx context.Context) error {
	a.mu.Lock()
	done := a.done
	a.mu.Unlock()

	if done == nil {
		return nil
	}

	select {
	case <-done.C():
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
