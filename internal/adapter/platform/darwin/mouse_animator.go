//go:build darwin

package darwin

/*
#include "accessibility.h"
*/
import "C"

import (
	"context"
	"image"
	"math"
	"sync"
	"time"

	"github.com/y3owk1n/neru/internal/domain/motion"
)

const (
	minStepDelay = 1 // Minimum delay between steps in ms
)

type cursorAnimationDone struct {
	ch   chan struct{}
	once sync.Once
}

func newCursorAnimationDone() *cursorAnimationDone {
	return &cursorAnimationDone{ch: make(chan struct{})}
}

func (d *cursorAnimationDone) close() {
	if d == nil {
		return
	}

	d.once.Do(func() {
		close(d.ch)
	})
}

// cursorRequest is one target. Completion is per session (see
// smoothCursorAnimator), so dropping a superseded target never releases a
// waiter early.
type cursorRequest struct {
	end              image.Point
	steps            int
	eventType        uint32
	button           uint32
	maxDuration      int
	durationPerPixel float64
	fixedDuration    int // when > 0, overrides the distance-derived duration
}

// smoothCursorAnimator glides the cursor toward the latest target on one
// worker goroutine, with a completion WaitForCursorIdle blocks on.
//
// Targets arriving mid-session share one completion, so a waiter tracks the
// latest target. Otherwise ActionService's move, wait, act would act at a point
// the cursor already left.
type smoothCursorAnimator struct {
	// pos samples the cursor and post emits one move event. Injected so tests
	// can drive the worker without cgo. cursorAnimator wires them to CoreGraphics.
	//
	// Both may run with a.mu held (post always does, see postIfCurrent), so
	// neither may call back into the animator.
	pos  func() image.Point
	post func(point image.Point, eventType, button uint32)

	mu     sync.Mutex
	reqCh  chan cursorRequest
	stopCh chan struct{}
	// done is the current session's completion, nil only between stop() and
	// the next session. Kept closed after a session ends so a late waiter sees
	// idle.
	done *cursorAnimationDone
	// busy means a session is running. A target submitted while busy joins it.
	busy bool
	// generation is bumped by stop() to drop steps from a canceled animation.
	// See postIfCurrent.
	generation uint64
	// pendingEnd is the in-flight target. Relative moves add to it so key
	// repeat loses no delta.
	pendingEnd image.Point
	hasPending bool
}

func newSmoothCursorAnimator(
	pos func() image.Point,
	post func(point image.Point, eventType, button uint32),
) *smoothCursorAnimator {
	return &smoothCursorAnimator{pos: pos, post: post}
}

// postCursorMoveEvent posts one cursor move or drag event through CoreGraphics.
func postCursorMoveEvent(point image.Point, eventType, button uint32) {
	pos := C.CGPoint{x: C.double(point.X), y: C.double(point.Y)}
	C.NeruPostMouseMoveEventWithButton(pos, C.CGEventType(eventType), C.CGMouseButton(button))
}

var cursorAnimator = newSmoothCursorAnimator(CursorPosition, postCursorMoveEvent)

func (a *smoothCursorAnimator) stop() {
	a.mu.Lock()
	stopCh := a.stopCh
	done := a.done
	a.reqCh = nil
	a.stopCh = nil
	a.done = nil

	// The worker may be past its stopCh check and about to post a step that
	// would drag the cursor back toward the old target. Bumping the generation
	// under the posting lock drops that step.
	a.generation++
	a.busy = false
	a.hasPending = false

	if stopCh != nil {
		close(stopCh)
	}
	a.mu.Unlock()

	done.close()
}

// pendingTarget returns the in-flight endpoint, or false when idle.
func (a *smoothCursorAnimator) pendingTarget() (image.Point, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.pendingEnd, a.hasPending
}

// settle cancels any animation and warps to its endpoint, so an action firing
// mid-animation acts where the user aimed.
func (a *smoothCursorAnimator) settle() {
	end, ok := a.takePendingForSettle()
	if !ok {
		return
	}

	eventType, button := dragEventType()
	pos := C.CGPoint{x: C.double(end.X), y: C.double(end.Y)}
	C.NeruMoveMouseWithTypeAndButton(pos, eventType, button)
}

// takePendingForSettle ends the animation and returns its endpoint, or false
// if none. Bumps the generation like stop() so no late step posts after the
// warp, and releases waiters.
func (a *smoothCursorAnimator) takePendingForSettle() (image.Point, bool) {
	a.mu.Lock()

	if !a.hasPending {
		a.mu.Unlock()

		return image.Point{}, false
	}

	end := a.pendingEnd
	stopCh := a.stopCh
	done := a.done
	a.reqCh = nil
	a.stopCh = nil
	a.done = nil
	a.generation++
	a.busy = false
	a.hasPending = false

	if stopCh != nil {
		close(stopCh)
	}
	a.mu.Unlock()

	done.close()

	return end, true
}

// currentGeneration returns the animation generation in effect right now.
func (a *smoothCursorAnimator) currentGeneration() uint64 {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.generation
}

// postIfCurrent posts one move unless its animation was canceled. Check and
// post share the lock with stop(), so no step escapes after stop() returns.
func (a *smoothCursorAnimator) postIfCurrent(
	generation uint64,
	point image.Point,
	eventType uint32,
	button uint32,
) bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.generation != generation {
		return false
	}

	a.post(point, eventType, button)

	return true
}

func (a *smoothCursorAnimator) wait(ctx context.Context) error {
	a.mu.Lock()
	done := a.done
	a.mu.Unlock()

	if done == nil {
		return nil
	}

	select {
	case <-done.ch:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (a *smoothCursorAnimator) animateTo(end image.Point, steps int, eventType, button uint32) {
	anim, ok := currentAnimation()
	maxDuration := 200
	durationPerPixel := 0.1
	if ok {
		maxDuration = anim.Cursor.MaxDuration
		durationPerPixel = anim.Cursor.DurationPerPixel
	}

	a.submit(cursorRequest{
		end:              end,
		steps:            steps,
		eventType:        eventType,
		button:           button,
		maxDuration:      maxDuration,
		durationPerPixel: durationPerPixel,
	})
}

// animateRelativeBy animates by delta over a fixed duration, so speed scales
// with the delta.
//
// The base is the pending endpoint, else the live cursor, plus delta, clamped.
// All of it runs under one lock hold so concurrent movers add up.
func (a *smoothCursorAnimator) animateRelativeBy(
	delta image.Point,
	clamp func(image.Point) image.Point,
	steps int,
	durationMs int,
	eventType, button uint32,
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
		eventType:     eventType,
		button:        button,
		fixedDuration: durationMs,
	})
}

func (a *smoothCursorAnimator) submit(req cursorRequest) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.submitLocked(req)
}

// submitLocked records req as the pending target and hands it to the worker,
// starting the worker and a new session when needed. Caller must hold a.mu.
func (a *smoothCursorAnimator) submitLocked(req cursorRequest) {
	if a.reqCh == nil {
		a.reqCh = make(chan cursorRequest, 1)
		a.stopCh = make(chan struct{})

		go a.run(a.reqCh, a.stopCh)
	}

	if !a.busy {
		a.done = newCursorAnimationDone()
		a.busy = true
	}

	a.pendingEnd = req.end
	a.hasPending = true

	a.enqueueLocked(req)
}

// enqueueLocked puts req on the worker channel, replacing any stale target.
// Caller must hold a.mu.
//
// Under the lock this is the only producer, so the send after the drain can't
// block. It's a blocking send so pendingTarget() never returns a dropped target.
func (a *smoothCursorAnimator) enqueueLocked(req cursorRequest) {
	select {
	case a.reqCh <- req:
		return
	default:
	}

	select {
	case <-a.reqCh:
	default:
	}

	a.reqCh <- req
}

func (a *smoothCursorAnimator) run(reqCh <-chan cursorRequest, stopCh <-chan struct{}) {
	timer := time.NewTimer(time.Hour)
	stopAndDrainTimer(timer)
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

func (a *smoothCursorAnimator) runRequest(
	req cursorRequest,
	reqCh <-chan cursorRequest,
	stopCh <-chan struct{},
	timer *time.Timer,
) {
restart:
	generation := a.currentGeneration()
	start := a.pos()
	distance := math.Hypot(float64(req.end.X-start.X), float64(req.end.Y-start.Y))

	duration := math.Min(float64(req.maxDuration), distance*req.durationPerPixel)
	if req.fixedDuration > 0 {
		duration = float64(req.fixedDuration)
	}

	if duration < motion.MinCursorAnimationDuration {
		duration = motion.MinCursorAnimationDuration
	}

	actualSteps := req.steps
	if actualSteps <= 0 {
		actualSteps = 10
	}

	maxSteps := max(int(duration/float64(minStepDelay)), 1)
	if actualSteps > maxSteps {
		actualSteps = maxSteps
	}

	stepDelayMs := max(int(math.Round(duration/float64(actualSteps))), minStepDelay)
	stepDelay := time.Duration(stepDelayMs) * time.Millisecond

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

		// stop() or settle() bumped the generation and closed the completion.
		if !a.postIfCurrent(generation, intermediate, req.eventType, req.button) {
			return
		}

		if step < actualSteps {
			timer.Reset(stepDelay)
			select {
			case <-stopCh:
				stopAndDrainTimer(timer)

				return
			case nextReq := <-reqCh:
				stopAndDrainTimer(timer)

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
// keeps the closed signal so a late waiter sees idle. A worker replaced by
// stop() or settle() (stopCh mismatch) does nothing.
func (a *smoothCursorAnimator) finishOrNext(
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

	done.close()

	return cursorRequest{}, false
}
