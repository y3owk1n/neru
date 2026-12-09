package scrollanim

import (
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/y3owk1n/neru/internal/domain/action"
)

const (
	// minScrollAnimationDuration floors the animation length, in ms.
	minScrollAnimationDuration = 10
	// minScrollStepDelay is the shortest gap between steps, in ms.
	minScrollStepDelay = 1
	// easeOutCubicExponent shapes the ease out curve.
	easeOutCubicExponent = 3
	// defaultScrollSteps replaces a step count <= 0. Config can't reach it
	// (ValidateSmoothScroll).
	defaultScrollSteps = 12
)

// Session is one backend's hold on the injection path for one animation.
// Modifiers stay held across every step so the scroll reads as one gesture.
type Session interface {
	// Granularity is the smallest distance this backend can express, in the
	// caller's pixels. Zero means continuous.
	Granularity() float64
	// Inject sends one chunk. With nonzero Granularity both deltas are exact
	// multiples of it.
	Inject(deltaX, deltaY float64) error
	// Close releases whatever begin acquired.
	Close()
}

// scrollChunks splits one axis of a scroll into one chunk per step. Easing is
// applied to the cumulative position, so rounding never accumulates.
//
// maxUnits caps a granular backend's travel in units of granularity. Zero
// means uncapped. delta can carry a preempted remainder (composeUndelivered).
func scrollChunks(delta float64, steps int, granularity float64, maxUnits int) []float64 {
	if steps <= 0 {
		steps = defaultScrollSteps
	}

	chunks := make([]float64, steps)
	if delta == 0 {
		return chunks
	}

	total := delta

	// Round to whole units, at least one, so truncated chunks still add up.
	if granularity > 0 {
		units := math.Max(math.Round(math.Abs(total)/granularity), 1)
		if maxUnits > 0 {
			units = math.Min(units, float64(maxUnits))
		}

		total = math.Copysign(units*granularity, total)
	}

	// A single unit goes out on the first step to avoid added latency.
	if granularity > 0 && math.Abs(total) == granularity {
		unit := granularity
		if total < 0 {
			unit = -granularity
		}

		chunks[0] = unit

		return chunks
	}

	var sent float64

	for step := 1; step <= steps; step++ {
		progress := float64(step) / float64(steps)
		eased := 1 - math.Pow(1-progress, easeOutCubicExponent)

		want := total*eased - sent

		chunk := want
		if granularity > 0 {
			chunk = math.Trunc(want/granularity) * granularity
		}

		chunks[step-1] = chunk
		sent += chunk
	}

	return chunks
}

// wholePixelChunks splits one axis of a scroll for a backend that posts
// whole pixels. Each step sends the change in the rounded eased position, so
// the chunks and any unsent remainder stay whole.
func wholePixelChunks(delta float64, steps int) []float64 {
	chunks := make([]float64, steps)

	var sent float64

	for step := 1; step <= steps; step++ {
		progress := float64(step) / float64(steps)
		eased := 1 - math.Pow(1-progress, easeOutCubicExponent)

		target := math.Round(delta * eased)
		chunks[step-1] = target - sent
		sent = target
	}

	return chunks
}

// scrollRequest is one animated scroll. A new request preempts the one in
// flight, so a plain scroll during a zoom cancels it. A queued one finishes
// first.
type scrollRequest struct {
	deltaX, deltaY   float64
	modifiers        action.Modifiers
	steps            int
	maxDuration      int
	durationPerPixel float64
	queued           bool
}

// composeUndelivered adds inflight's unsent remainder (remX, remY) to next
// when both have the same modifiers, so a held key travels as far as
// repeated presses. With different modifiers the remainder is dropped.
func composeUndelivered(next, inflight scrollRequest, remX, remY float64) scrollRequest {
	if next.modifiers != inflight.modifiers {
		return next
	}

	next.deltaX += remX
	next.deltaY += remY

	return next
}

// Animator spreads a scroll over time on one worker goroutine. The latest
// request wins.
type Animator struct {
	// begin opens a session on the live backend.
	begin func(action.Modifiers) (Session, error)
	// maxUnits caps one request's travel in units of Granularity. Zero means
	// uncapped.
	maxUnits int
	// wholePixels splits requests with wholePixelChunks and ignores
	// Granularity.
	wholePixels bool

	mu     sync.Mutex
	reqCh  chan scrollRequest
	stopCh chan struct{}

	// running is set while the worker plays a request.
	running atomic.Bool

	// injectSem is a size-1 semaphore held across each session open, chunk
	// and close. Once Stop holds it, no chunk is in flight or will start. It
	// also orders a stale worker's modifier release before the next press.
	// Never held with mu.
	injectSem chan struct{}
}

// New returns an animator that opens a session with begin for each request.
// maxUnits caps travel in units of Granularity, zero for uncapped. begin
// errors are dropped, so callers must check the backend before Animate.
func New(begin func(action.Modifiers) (Session, error), maxUnits int) *Animator {
	return &Animator{begin: begin, maxUnits: maxUnits, injectSem: make(chan struct{}, 1)}
}

// NewWholePixels is New for a backend that posts whole pixels, as macOS
// does. A held key then travels exactly as far as the same presses.
func NewWholePixels(begin func(action.Modifiers) (Session, error)) *Animator {
	animator := New(begin, 0)
	animator.wholePixels = true

	return animator
}

// Stop cancels any animation in flight and waits for its current chunk.
func (a *Animator) Stop() {
	a.mu.Lock()
	stopCh := a.stopCh
	a.reqCh = nil
	a.stopCh = nil

	if stopCh != nil {
		close(stopCh)
	}

	a.mu.Unlock()

	// Wait out the chunk in flight so it can't land after the replacing
	// scroll.
	a.injectSem <- struct{}{}

	<-a.injectSem
}

// Animate hands a request to the worker, replacing any request already queued.
func (a *Animator) Animate(
	deltaX, deltaY int,
	modifiers action.Modifiers,
	steps int,
	maxDuration int,
	durationPerPixel float64,
) {
	a.send(scrollRequest{
		deltaX:           float64(deltaX),
		deltaY:           float64(deltaY),
		modifiers:        modifiers,
		steps:            steps,
		maxDuration:      maxDuration,
		durationPerPixel: durationPerPixel,
	})
}

// Queue is Animate for a request that no later one cuts short. The next
// request waits for it, so an unanimated scroll paced over frames lands whole.
func (a *Animator) Queue(
	deltaX, deltaY int,
	modifiers action.Modifiers,
	steps int,
	maxDuration int,
	durationPerPixel float64,
) {
	a.send(scrollRequest{
		deltaX:           float64(deltaX),
		deltaY:           float64(deltaY),
		modifiers:        modifiers,
		steps:            steps,
		maxDuration:      maxDuration,
		durationPerPixel: durationPerPixel,
		queued:           true,
	})
}

// Busy reports whether a request is playing or waiting.
func (a *Animator) Busy() bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.running.Load() || len(a.reqCh) > 0
}

func (a *Animator) send(req scrollRequest) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.reqCh == nil {
		a.reqCh = make(chan scrollRequest, 1)
		a.stopCh = make(chan struct{})

		go a.run(a.reqCh, a.stopCh)
	}

	a.enqueueLocked(req)
}

// enqueueLocked queues req, folding in any request the worker hasn't taken.
// Caller must hold a.mu, which makes this the only producer, so the send
// after draining can't block.
func (a *Animator) enqueueLocked(req scrollRequest) {
	select {
	case a.reqCh <- req:
		return
	default:
	}

	select {
	case waiting := <-a.reqCh:
		req = composeUndelivered(req, waiting, waiting.deltaX, waiting.deltaY)
		// A paced request keeps its frames when a short one folds into it.
		if waiting.queued {
			req.queued = true
			req.steps = max(req.steps, waiting.steps)
			req.maxDuration = max(req.maxDuration, waiting.maxDuration)
		}
	default:
	}

	select {
	case a.reqCh <- req:
	default:
	}
}

// underFence runs call while holding injectSem. With a non-nil stopCh the
// call is skipped if canceled while waiting. It reports whether call ran.
func (a *Animator) underFence(call func(), stopCh <-chan struct{}) bool {
	a.injectSem <- struct{}{}
	defer func() { <-a.injectSem }()

	if stopCh != nil {
		select {
		case <-stopCh:
			return false
		default:
		}
	}

	call()

	return true
}

func (a *Animator) run(reqCh <-chan scrollRequest, stopCh <-chan struct{}) {
	timer := time.NewTimer(time.Hour)

	stopAndDrainTimer(timer)
	defer timer.Stop()

	for {
		select {
		case <-stopCh:
			return
		case req := <-reqCh:
			a.running.Store(true)
			a.runRequest(req, reqCh, stopCh, timer)
			a.running.Store(false)
		}
	}
}

// runRequest animates one request and any that preempt it. Each request
// opens its own session.
func (a *Animator) runRequest(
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

// runOnce plays one request's schedule. It reports the request that preempted
// this one, if any.
func (a *Animator) runOnce(
	req scrollRequest,
	reqCh <-chan scrollRequest,
	stopCh <-chan struct{},
	timer *time.Timer,
) (scrollRequest, bool) {
	if req.deltaX == 0 && req.deltaY == 0 {
		return scrollRequest{}, false
	}

	var (
		session Session
		err     error
	)

	// Opening presses modifier keys, so it runs under the fence and checks
	// stopCh, or it could press before a stopped worker released.
	opened := a.underFence(func() { session, err = a.begin(req.modifiers) }, stopCh)
	if !opened {
		return scrollRequest{}, false
	}

	if err != nil {
		// The backend broke after the caller checked it (lost portal grant or
		// compositor). Unreported.
		return scrollRequest{}, false
	}

	// Close always runs (nil stopCh), or a modifier stays held.
	defer a.underFence(session.Close, nil)

	steps, stepDelay := scrollScheduleTiming(req)

	var chunksX, chunksY []float64

	if a.wholePixels {
		chunksX = wholePixelChunks(req.deltaX, steps)
		chunksY = wholePixelChunks(req.deltaY, steps)
	} else {
		granularity := session.Granularity()
		chunksX = scrollChunks(req.deltaX, steps, granularity, a.maxUnits)
		chunksY = scrollChunks(req.deltaY, steps, granularity, a.maxUnits)
	}

	// A nil channel never receives, so a queued request isn't preempted.
	preempt := reqCh
	if req.queued {
		preempt = nil
	}

	for step := range steps {
		select {
		case <-stopCh:
			return scrollRequest{}, false
		case next := <-preempt:
			// Chunks from step on haven't gone out.
			return composeUndelivered(
				next, req, sumFrom(chunksX, step), sumFrom(chunksY, step),
			), true
		default:
		}

		if chunksX[step] != 0 || chunksY[step] != 0 {
			var injectErr error

			injected := a.underFence(func() {
				injectErr = session.Inject(chunksX[step], chunksY[step])
			}, stopCh)

			if !injected {
				return scrollRequest{}, false
			}

			if injectErr != nil {
				// Backend gone. Stop now. The deferred close cleans up.
				return scrollRequest{}, false
			}
		}

		if step == steps-1 {
			break
		}

		timer.Reset(stepDelay)

		select {
		case <-stopCh:
			stopAndDrainTimer(timer)

			return scrollRequest{}, false
		case next := <-preempt:
			stopAndDrainTimer(timer)

			// This chunk went out. The remainder starts at the next.
			return composeUndelivered(
				next, req, sumFrom(chunksX, step+1), sumFrom(chunksY, step+1),
			), true
		case <-timer.C:
		}
	}

	return scrollRequest{}, false
}

// sumFrom totals chunks from index from on.
func sumFrom(chunks []float64, from int) float64 {
	var total float64

	for _, chunk := range chunks[from:] {
		total += chunk
	}

	return total
}

// scrollScheduleTiming returns the step count and step gap for req.
func scrollScheduleTiming(req scrollRequest) (int, time.Duration) {
	magnitude := math.Hypot(req.deltaX, req.deltaY)

	duration := math.Min(float64(req.maxDuration), magnitude*req.durationPerPixel)
	if duration < minScrollAnimationDuration {
		duration = minScrollAnimationDuration
	}

	steps := req.steps
	if steps <= 0 {
		steps = defaultScrollSteps
	}

	maxSteps := max(int(duration/float64(minScrollStepDelay)), 1)
	if steps > maxSteps {
		steps = maxSteps
	}

	stepDelayMs := max(int(math.Round(duration/float64(steps))), minScrollStepDelay)

	return steps, time.Duration(stepDelayMs) * time.Millisecond
}

// stopAndDrainTimer stops timer and clears any pending tick so the next
// Reset starts clean.
func stopAndDrainTimer(timer *time.Timer) {
	if timer.Stop() {
		return
	}

	select {
	case <-timer.C:
	default:
	}
}
