//go:build darwin

package darwin

/*
#include "accessibility.h"
*/
import "C"

import (
	"image"
	"math"
	"sync"
	"time"

	"github.com/y3owk1n/neru/internal/domain/action"
)

const (
	minScrollAnimationDuration = 10 // Minimum animation duration in ms
	minScrollStepDelay         = 1  // Minimum delay between steps in ms
	easeOutCubicExponent       = 3  // Exponent for ease-out cubic easing
	// defaultScrollSteps is used when a direct caller passes steps <= 0, to
	// avoid a divide by zero. ValidateSmoothScroll already requires steps >= 1. Linux
	// uses the same fallback.
	defaultScrollSteps = 12
)

// scrollRequest is one animated scroll. Modifiers belong to the request, so a
// plain scroll_down arriving mid-zoom cancels the zoom and finishes unmodified.
type scrollRequest struct {
	deltaX, deltaY   int
	modifiers        action.Modifiers
	steps            int
	maxDuration      int
	durationPerPixel float64
}

type scrollAnimator struct {
	// pos samples the cursor and post emits one scroll chunk there. Injected so
	// tests can drive the schedule without cgo. Neither may call back into the
	// animator.
	pos  func() image.Point
	post func(at image.Point, deltaX, deltaY int, modifiers action.Modifiers)

	mu     sync.Mutex
	reqCh  chan scrollRequest
	stopCh chan struct{}
}

// postScrollEvent posts one scroll chunk at point through CoreGraphics.
func postScrollEvent(at image.Point, deltaX, deltaY int, modifiers action.Modifiers) {
	cgPos := C.CGPoint{x: C.double(at.X), y: C.double(at.Y)}
	C.NeruScrollAtPoint(cgPos, C.int(deltaX), C.int(deltaY), modifiersToCGEventFlags(modifiers))
}

var scrollAnim = newScrollAnimator(CursorPosition, postScrollEvent)

func newScrollAnimator(
	pos func() image.Point,
	post func(at image.Point, deltaX, deltaY int, modifiers action.Modifiers),
) *scrollAnimator {
	return &scrollAnimator{pos: pos, post: post}
}

func (a *scrollAnimator) stop() {
	a.mu.Lock()
	stopCh := a.stopCh
	a.reqCh = nil
	a.stopCh = nil

	if stopCh != nil {
		close(stopCh)
	}
	a.mu.Unlock()
}

func (a *scrollAnimator) animate(
	deltaX, deltaY int,
	modifiers action.Modifiers,
	steps int,
	maxDuration int,
	durationPerPixel float64,
) {
	req := scrollRequest{
		deltaX:           deltaX,
		deltaY:           deltaY,
		modifiers:        modifiers,
		steps:            steps,
		maxDuration:      maxDuration,
		durationPerPixel: durationPerPixel,
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	if a.reqCh == nil {
		a.reqCh = make(chan scrollRequest, 1)
		a.stopCh = make(chan struct{})

		go a.run(a.reqCh, a.stopCh)
	}

	a.enqueueLocked(req)
}

// enqueueLocked puts req on the worker channel, folding in any request still
// queued via composeUndelivered, the same rule the worker uses on preemption.
// Caller must hold a.mu, which makes this the only producer, so the send after
// the drain can't block.
func (a *scrollAnimator) enqueueLocked(req scrollRequest) {
	select {
	case a.reqCh <- req:
		return
	default:
	}

	select {
	case queued := <-a.reqCh:
		req = composeUndelivered(req, queued, queued.deltaX, queued.deltaY)
	default:
	}

	select {
	case a.reqCh <- req:
	default:
	}
}

func (a *scrollAnimator) run(reqCh <-chan scrollRequest, stopCh <-chan struct{}) {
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

// runRequest plays req, then any request that preempts it, with the leftover
// delta folded in by composeUndelivered.
func (a *scrollAnimator) runRequest(
	req scrollRequest,
	reqCh <-chan scrollRequest,
	stopCh <-chan struct{},
	timer *time.Timer,
) {
	for {
		next, restart := a.runOnce(req, reqCh, stopCh, timer)
		if !restart {
			return
		}

		req = next
	}
}

// runOnce plays one request and returns the one that preempted it, if any.
func (a *scrollAnimator) runOnce(
	req scrollRequest,
	reqCh <-chan scrollRequest,
	stopCh <-chan struct{},
	timer *time.Timer,
) (scrollRequest, bool) {
	magnitude := math.Hypot(float64(req.deltaX), float64(req.deltaY))
	if magnitude == 0 {
		return scrollRequest{}, false
	}

	duration := math.Min(float64(req.maxDuration), magnitude*req.durationPerPixel)
	if duration < minScrollAnimationDuration {
		duration = minScrollAnimationDuration
	}

	actualSteps := req.steps
	if actualSteps <= 0 {
		actualSteps = defaultScrollSteps
	}

	maxSteps := max(int(duration/float64(minScrollStepDelay)), 1)
	if actualSteps > maxSteps {
		actualSteps = maxSteps
	}

	stepDelayMs := max(int(math.Round(duration/float64(actualSteps))), minScrollStepDelay)

	stepDelay := time.Duration(stepDelayMs) * time.Millisecond

	// sentX and sentY are what went out. Each chunk is the gap between two
	// points on the eased curve, so the sent totals reach the full delta on the
	// last step and the remainder is the delta minus sent.
	var sentX, sentY int

	for step := 1; step <= actualSteps; step++ {
		select {
		case <-stopCh:
			return scrollRequest{}, false
		case next := <-reqCh:
			return composeUndelivered(next, req, req.deltaX-sentX, req.deltaY-sentY), true
		default:
		}

		t := float64(step) / float64(actualSteps)
		eased := 1 - math.Pow(1-t, easeOutCubicExponent)

		targetX := int(math.Round(float64(req.deltaX) * eased))
		targetY := int(math.Round(float64(req.deltaY) * eased))

		chunkX := targetX - sentX
		chunkY := targetY - sentY
		sentX = targetX
		sentY = targetY

		// Each chunk is posted with its request's modifiers, so a preempting
		// request uses its own.
		a.post(a.pos(), chunkX, chunkY, req.modifiers)

		if step < actualSteps {
			timer.Reset(stepDelay)
			select {
			case <-stopCh:
				stopAndDrainTimer(timer)

				return scrollRequest{}, false
			case next := <-reqCh:
				stopAndDrainTimer(timer)

				return composeUndelivered(next, req, req.deltaX-sentX, req.deltaY-sentY), true
			case <-timer.C:
			}
		}
	}

	return scrollRequest{}, false
}

// composeUndelivered adds inflight's unsent remainder (remX, remY) to next when
// both have the same modifiers. That's key repeat, and without it a held
// scroll key travels less than the same number of presses. With different
// modifiers the remainder is dropped (see scrollRequest).
func composeUndelivered(next, inflight scrollRequest, remX, remY int) scrollRequest {
	if next.modifiers != inflight.modifiers {
		return next
	}

	next.deltaX += remX
	next.deltaY += remY

	return next
}

func stopAndDrainTimer(timer *time.Timer) {
	if timer.Stop() {
		return
	}

	select {
	case <-timer.C:
	default:
	}
}
