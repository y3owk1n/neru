package cursoranim

import (
	"context"
	"image"
	"math"
	"sync"
	"time"

	"github.com/y3owk1n/neru/v2/internal/domain/motion"
)

// Animations are floored at motion.MinCursorAnimationDuration, the same
// constant ValidateSmoothCursor uses.
const (
	// MinStepDelay is the shortest gap between steps in ms. A timer floor,
	// not a config value.
	MinStepDelay = 1
	// DefaultSteps is used when a caller passes steps <= 0. Matching
	// config.DefaultSmoothCursorSteps is a coincidence, so don't tie them.
	DefaultSteps = 10
)

// Done is the completion signal WaitForCursorIdle blocks on. Closes once.
type Done struct {
	ch   chan struct{}
	once sync.Once
}

// NewDone returns an open completion signal.
func NewDone() *Done {
	return &Done{ch: make(chan struct{})}
}

// C returns the channel that closes when the signal does.
func (d *Done) C() <-chan struct{} {
	return d.ch
}

// Close closes the signal. Safe to repeat and on nil.
func (d *Done) Close() {
	if d == nil {
		return
	}

	d.once.Do(func() {
		close(d.ch)
	})
}

// cursorRequest is one target. Completion is per session (see Animator), so
// dropping a superseded target never releases a waiter early.
type cursorRequest struct {
	end              image.Point
	steps            int
	maxDuration      int
	durationPerPixel float64
	fixedDuration    int // when > 0, overrides the distance-derived duration
}

// Animator glides the cursor toward the latest target on one worker goroutine.
// A direct move cancels the animation, and Stop fences on injectSem so no
// canceled step is injected after the warp. Step errors are dropped.
// MoveCursorToPoint still returns them.
//
// Targets arriving mid-session share one completion. pos is sampled once per
// request, so a bad read bends the path but not the landing point.
type Animator struct {
	pos  func() image.Point
	move func(image.Point) error
	// scale is pixels per point at a glide's target, or nil for 1.
	scale func(image.Point) float64

	mu     sync.Mutex
	reqCh  chan cursorRequest
	stopCh chan struct{}
	done   *Done // current session completion; nil only between Stop and the next session
	busy   bool  // a session is in progress (worker actively draining toward a target)

	// pendingEnd is the in-flight target. Relative moves add to it, so key
	// repeat loses no delta to a stale cursor read.
	pendingEnd image.Point
	hasPending bool

	// injectSem is a size-1 semaphore around each injected step. The worker
	// re-checks stopCh under it, so once Stop holds it no canceled step runs.
	// Never held with mu.
	injectSem chan struct{}
}

// New returns an animator that reads the cursor with pos and injects each
// step with move.
func New(
	pos func() image.Point,
	move func(image.Point) error,
) *Animator {
	return &Animator{
		pos:       pos,
		move:      move,
		injectSem: make(chan struct{}, 1),
	}
}

// NewScaled is New for a platform whose pixels are smaller than points.
// durationPerPixel is per point, divided by scale at the glide's target.
// scale runs on the worker, so it may block.
func NewScaled(
	pos func() image.Point,
	move func(image.Point) error,
	scale func(image.Point) float64,
) *Animator {
	animator := New(pos, move)
	animator.scale = scale

	return animator
}

// Stop cancels any animation and releases waiters so a direct warp wins.
func (a *Animator) Stop() {
	a.mu.Lock()
	stopCh := a.stopCh
	done := a.done
	a.reqCh = nil
	a.stopCh = nil
	a.done = nil
	a.busy = false
	a.hasPending = false

	if stopCh != nil {
		close(stopCh)
	}
	a.mu.Unlock()

	done.Close()

	// Once we hold injectSem, any running step is done and later ones skip,
	// so the caller's direct move is the last one injected.
	a.injectSem <- struct{}{}

	<-a.injectSem
}

// Settle cancels any animation and warps to its endpoint, so a click goes
// where the user aimed without waiting. Warps under injectSem, like Stop.
func (a *Animator) Settle() {
	a.mu.Lock()

	if !a.hasPending {
		a.mu.Unlock()

		return
	}

	end := a.pendingEnd
	stopCh := a.stopCh
	done := a.done
	a.reqCh = nil
	a.stopCh = nil
	a.done = nil
	a.busy = false
	a.hasPending = false

	if stopCh != nil {
		close(stopCh)
	}
	a.mu.Unlock()

	done.Close()

	a.injectSem <- struct{}{}

	_ = a.move(end)

	<-a.injectSem
}

// Wait blocks until the current session finishes or ctx is canceled. Returns at
// once with no session.
func (a *Animator) Wait(ctx context.Context) error {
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

// AnimateTo enqueues an animation toward end, joining any running session.
// Worker start and enqueue share one a.mu hold so a concurrent Stop can't
// strand the request on an orphaned channel.
func (a *Animator) AnimateTo(
	end image.Point,
	steps, maxDuration int,
	durationPerPixel float64,
) {
	req := cursorRequest{
		end:              end,
		steps:            steps,
		maxDuration:      maxDuration,
		durationPerPixel: durationPerPixel,
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	a.submitLocked(req)
}

// AnimateRelativeBy animates by delta over a fixed duration, so speed scales
// with the delta. The base is the pending endpoint, else the sampled position.
// Computed and submitted under one lock hold so concurrent movers add up.
func (a *Animator) AnimateRelativeBy(
	delta image.Point,
	clamp func(image.Point) image.Point,
	steps int,
	durationMs int,
) {
	a.mu.Lock()
	defer a.mu.Unlock()

	base := a.pendingEnd
	if !a.hasPending {
		base = a.pos()
	}

	end := clamp(base.Add(delta))
	if end == base {
		// Zero or clamped away at an edge. Nothing to do.
		return
	}

	a.submitLocked(cursorRequest{
		end:           end,
		steps:         steps,
		fixedDuration: durationMs,
	})
}

// pendingTarget returns the in-flight endpoint, or false when idle.
func (a *Animator) pendingTarget() (image.Point, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.pendingEnd, a.hasPending
}

// stepMove injects one step under injectSem. Returns false and skips once
// stopCh is closed.
func (a *Animator) stepMove(point image.Point, stopCh <-chan struct{}) bool {
	a.injectSem <- struct{}{}
	defer func() { <-a.injectSem }()

	select {
	case <-stopCh:
		return false
	default:
	}

	// Best-effort, see Animator.
	_ = a.move(point)

	return true
}

// submitLocked records req as the pending target and hands it to the worker,
// starting the worker and a new session when needed. Caller must hold a.mu.
func (a *Animator) submitLocked(req cursorRequest) {
	if a.reqCh == nil {
		a.reqCh = make(chan cursorRequest, 1)
		a.stopCh = make(chan struct{})

		go a.run(a.reqCh, a.stopCh)
	}

	if !a.busy {
		a.done = NewDone()
		a.busy = true
	}

	a.pendingEnd = req.end
	a.hasPending = true

	a.enqueueLocked(req)
}

// enqueueLocked puts req on the worker channel, replacing any stale target.
// Caller must hold a.mu, which makes this the only producer, so the send after
// the drain can't block.
func (a *Animator) enqueueLocked(req cursorRequest) {
	select {
	case a.reqCh <- req:
		return
	default:
	}

	select {
	case <-a.reqCh:
	default:
	}

	select {
	case a.reqCh <- req:
	default:
	}
}

func (a *Animator) run(reqCh <-chan cursorRequest, stopCh <-chan struct{}) {
	timer := time.NewTimer(time.Hour)

	StopAndDrainTimer(timer)
	defer timer.Stop()

	for {
		select {
		case <-stopCh:
			return
		case req := <-reqCh:
			a.runRequest(req, reqCh, stopCh, timer)
		}
	}
}

func (a *Animator) runRequest(
	req cursorRequest,
	reqCh <-chan cursorRequest,
	stopCh <-chan struct{},
	timer *time.Timer,
) {
restart:
	start := a.pos()

	distance := math.Hypot(float64(req.end.X-start.X), float64(req.end.Y-start.Y))

	perPixel := req.durationPerPixel
	if a.scale != nil {
		if scale := a.scale(req.end); scale > 0 {
			perPixel /= scale
		}
	}

	duration := math.Min(float64(req.maxDuration), distance*perPixel)
	if req.fixedDuration > 0 {
		duration = float64(req.fixedDuration)
	}

	actualSteps, stepDelay := Schedule(duration, req.steps)

	for step := 1; step <= actualSteps; step++ {
		select {
		case <-stopCh:
			return
		case nextReq := <-reqCh:
			req = nextReq

			goto restart
		default:
		}

		progress := float64(step) / float64(actualSteps)
		intermediate := image.Point{
			X: int(float64(start.X) + float64(req.end.X-start.X)*progress),
			Y: int(float64(start.Y) + float64(req.end.Y-start.Y)*progress),
		}

		if !a.stepMove(intermediate, stopCh) {
			return
		}

		if step < actualSteps {
			timer.Reset(stepDelay)

			select {
			case <-stopCh:
				StopAndDrainTimer(timer)

				return
			case nextReq := <-reqCh:
				StopAndDrainTimer(timer)

				req = nextReq

				goto restart
			case <-timer.C:
			}
		}
	}

	// Target reached. Keep the session going if a newer target is queued.
	next, ok := a.finishOrNext(reqCh, stopCh)
	if ok {
		req = next

		goto restart
	}
}

// finishOrNext returns the next queued target or ends the session. a.done
// keeps the closed signal so a late WaitForCursorIdle sees idle. A worker
// replaced by Stop (stopCh mismatch) does nothing.
func (a *Animator) finishOrNext(
	reqCh <-chan cursorRequest,
	stopCh <-chan struct{},
) (cursorRequest, bool) {
	a.mu.Lock()

	if a.stopCh != stopCh {
		a.mu.Unlock()

		return cursorRequest{}, false
	}

	select {
	case next := <-reqCh:
		a.mu.Unlock()

		return next, true
	default:
	}

	done := a.done
	a.busy = false
	a.hasPending = false
	a.mu.Unlock()

	done.Close()

	return cursorRequest{}, false
}

// Schedule splits a move of durationMs into steps and returns the step count
// and the delay between steps. durationMs is floored at
// motion.MinCursorAnimationDuration, and there is at most one step per
// MinStepDelay.
func Schedule(durationMs float64, steps int) (int, time.Duration) {
	durationMs = max(durationMs, motion.MinCursorAnimationDuration)

	if steps <= 0 {
		steps = DefaultSteps
	}

	steps = min(steps, max(int(durationMs/float64(MinStepDelay)), 1))
	stepDelayMs := max(int(math.Round(durationMs/float64(steps))), MinStepDelay)

	return steps, time.Duration(stepDelayMs) * time.Millisecond
}

// StopAndDrainTimer stops timer and clears any pending tick so the next Reset
// starts clean.
func StopAndDrainTimer(timer *time.Timer) {
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
}
