package scrollanim

import (
	"math"
	"sync"
	"testing"
	"time"

	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/action"
)

// testNotch and testMaxUnits are the Linux X11 notch and per request cap.
const (
	testNotch    = 30
	testMaxUnits = 50
)

// fakeScrollSession fakes a backend so the schedule runs without a compositor.
type fakeScrollSession struct {
	mu        sync.Mutex
	gran      float64
	chunks    [][2]float64
	closed    bool
	injectErr error
}

func (s *fakeScrollSession) Granularity() float64 { return s.gran }

func (s *fakeScrollSession) Inject(deltaX, deltaY float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.chunks = append(s.chunks, [2]float64{deltaX, deltaY})

	return s.injectErr
}

func (s *fakeScrollSession) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.closed = true
}

func (s *fakeScrollSession) traveled() (float64, float64) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var totalX, totalY float64

	for _, chunk := range s.chunks {
		totalX += chunk[0]
		totalY += chunk[1]
	}

	return totalX, totalY
}

func (s *fakeScrollSession) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.closed
}

func sum(values []float64) float64 {
	var total float64

	for _, value := range values {
		total += value
	}

	return total
}

func TestScrollChunks_Distance(t *testing.T) {
	tests := []struct {
		name        string
		delta       float64
		steps       int
		granularity float64
	}{
		{name: "one line down", delta: -50, steps: 20},
		{name: "half a page up", delta: 500, steps: 20},
		{name: "a single step", delta: 300, steps: 1},
		{name: "more steps than pixels", delta: 7, steps: 64},
		{name: "wheel units, one line down", delta: -50, steps: 20, granularity: testWheelUnit},
		{name: "wheel units, half a page up", delta: 500, steps: 20, granularity: testWheelUnit},
		{name: "wheel units, a single step", delta: 300, steps: 1, granularity: testWheelUnit},
		{
			name:        "wheel units, more steps than pixels",
			delta:       7,
			steps:       64,
			granularity: testWheelUnit,
		},
		{name: "wheel units, a single pixel", delta: 1, steps: 12, granularity: testWheelUnit},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			chunks := scrollChunks(test.delta, test.steps, test.granularity, 0)

			if len(chunks) != test.steps {
				t.Fatalf("got %d chunks, want %d", len(chunks), test.steps)
			}

			if got := sum(chunks); math.Abs(got-test.delta) > 1e-9 {
				t.Errorf("chunks total %v, want %v", got, test.delta)
			}
		})
	}
}

func TestScrollChunks_EasesOut(t *testing.T) {
	tests := []struct {
		name        string
		delta       float64
		steps       int
		granularity float64
	}{
		{name: "continuous", delta: -1000, steps: 10},
		{name: "wheel units", delta: -10, steps: 12, granularity: testWheelUnit},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			chunks := scrollChunks(test.delta, test.steps, test.granularity, 0)

			for index, chunk := range chunks {
				if test.granularity > 0 {
					units := chunk / test.granularity
					if math.Abs(units-math.Round(units)) > 1e-9 {
						t.Errorf("chunk %d = %v pixels, which is not a whole number of units",
							index, chunk)
					}
				}

				// On a granular backend the last chunk gets the truncation
				// leftover, possibly one unit after zeros. Skip it.
				if test.granularity > 0 && index == len(chunks)-1 {
					continue
				}

				if index > 0 && math.Abs(chunk) > math.Abs(chunks[index-1])+1e-9 {
					t.Fatalf(
						"chunk %d (%v) is longer than chunk %d (%v); the curve is not easing out",
						index, chunk, index-1, chunks[index-1])
				}
			}

			if chunks[0] >= 0 || chunks[0] <= test.delta {
				t.Errorf("first chunk = %v, want a negative fraction of the %v delta",
					chunks[0], test.delta)
			}
		})
	}
}

func TestScrollChunks_GranularWholeUnits(t *testing.T) {
	const notch = testNotch

	chunks := scrollChunks(-500, 20, notch, testMaxUnits)

	for i, chunk := range chunks {
		if math.Mod(chunk, notch) != 0 {
			t.Errorf("chunk %d = %v, which is not a whole multiple of %v", i, chunk, notch)
		}
	}

	// The unanimated X11 path sends 500 px rounded to the nearest notch, 17.
	// Rounding per step would lose several.
	if got, want := sum(chunks), -17*float64(notch); got != want {
		t.Errorf("chunks total %v, want %v (17 notches)", got, want)
	}
}

func TestScrollChunks_OneUnitImmediate(t *testing.T) {
	const notch = testNotch

	// Under a notch, exactly a notch, and the largest that still rounds to one.
	for _, delta := range []float64{10, -10, 1, -1, notch, -notch, 44, -44} {
		chunks := scrollChunks(delta, 20, notch, testMaxUnits)

		want := float64(notch)
		if delta < 0 {
			want = -want
		}

		if got := sum(chunks); got != want {
			t.Errorf("scrollChunks(%v, …) totals %v, want %v", delta, got, want)
		}

		if chunks[0] != want {
			t.Errorf("scrollChunks(%v, …) puts %v on the first step, want the whole %v "+
				"— a one-notch scroll must not be delayed", delta, chunks[0], want)
		}
	}
}

func TestScrollChunks_GranularCap(t *testing.T) {
	const notch = testNotch

	chunks := scrollChunks(1000000, 20, notch, testMaxUnits)

	if got, want := sum(chunks), float64(testMaxUnits*notch); got != want {
		t.Errorf("chunks total %v, want the %d-notch ceiling (%v)",
			got, testMaxUnits, want)
	}

	// A continuous backend has no cap. A modified go_bottom goes as far as an
	// unmodified one.
	if got := sum(scrollChunks(1000000, 20, 0, testMaxUnits)); got != 1000000 {
		t.Errorf("continuous chunks total %v, want the full 1000000", got)
	}
}

func TestWholePixelChunks(t *testing.T) {
	tests := []struct {
		name  string
		delta float64
		steps int
		want  []float64
	}{
		{name: "rounds the eased position", delta: 10, steps: 4, want: []float64{6, 3, 1, 0}},
		{name: "negative tie rounds away from zero", delta: -4, steps: 2, want: []float64{-4, 0}},
		{name: "one step", delta: 7, steps: 1, want: []float64{7}},
		{name: "zero", delta: 0, steps: 3, want: []float64{0, 0, 0}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := wholePixelChunks(test.delta, test.steps)
			if len(got) != len(test.want) {
				t.Fatalf(
					"wholePixelChunks(%v, %d) = %v, want %v",
					test.delta,
					test.steps,
					got,
					test.want,
				)
			}

			for index := range got {
				if got[index] != test.want[index] {
					t.Fatalf("wholePixelChunks(%v, %d) = %v, want %v",
						test.delta, test.steps, got, test.want)
				}
			}
		})
	}
}

func TestAnimator_AnimateDistance(t *testing.T) {
	session := &fakeScrollSession{}
	animator := New(
		func(_ action.Modifiers) (Session, error) { return session, nil },
		testMaxUnits,
	)

	t.Cleanup(animator.Stop)

	// Both axes at once. scroll_right with scroll_down must be one diagonal
	// animation with neither axis lost.
	animator.Animate(120, -500, 0, 8, 40, 0.1)

	waitFor(t, func() bool { return session.isClosed() })

	horizontal, vertical := session.traveled()
	if vertical != -500 {
		t.Errorf("the animation traveled %v vertically, want -500", vertical)
	}

	if horizontal != 120 {
		t.Errorf("the animation traveled %v horizontally, want 120", horizontal)
	}
}

func TestAnimator_AnimateRunningModifiers(t *testing.T) {
	session := &fakeScrollSession{}

	var (
		guard   sync.Mutex
		opens   int
		lastMod action.Modifiers
	)

	animator := New(func(modifiers action.Modifiers) (Session, error) {
		guard.Lock()
		opens++
		lastMod = modifiers
		guard.Unlock()

		return session, nil
	}, testMaxUnits)

	t.Cleanup(animator.Stop)

	animator.Animate(0, -300, action.ModCtrl, 6, 30, 0.1)

	waitFor(t, func() bool { return session.isClosed() })

	guard.Lock()
	defer guard.Unlock()

	if opens != 1 {
		t.Errorf("the animation opened %d sessions, want exactly 1", opens)
	}

	if lastMod != action.ModCtrl {
		t.Errorf("the session was opened with %v, want ctrl", lastMod)
	}
}

func TestAnimator_AnimateNoSession(t *testing.T) {
	var (
		guard sync.Mutex
		tries int
	)

	animator := New(func(_ action.Modifiers) (Session, error) {
		guard.Lock()
		tries++
		guard.Unlock()

		return nil, derrors.New(derrors.CodeNotSupported, "no backend")
	}, testMaxUnits)

	t.Cleanup(animator.Stop)

	animator.Animate(0, -300, 0, 6, 30, 0.1)

	waitFor(t, func() bool {
		guard.Lock()
		defer guard.Unlock()

		return tries >= 1
	})

	// Well past the 30ms animation. A per step retry would have happened by now.
	time.Sleep(60 * time.Millisecond)

	guard.Lock()
	defer guard.Unlock()

	if tries != 1 {
		t.Errorf("the animation tried to open a session %d times, want 1", tries)
	}
}

func TestAnimator_AnimateEmpty(t *testing.T) {
	var (
		guard sync.Mutex
		opens int
	)

	animator := New(func(_ action.Modifiers) (Session, error) {
		guard.Lock()
		opens++
		guard.Unlock()

		return &fakeScrollSession{}, nil
	}, testMaxUnits)

	t.Cleanup(animator.Stop)

	animator.Animate(0, 0, 0, 6, 30, 0.1)

	time.Sleep(50 * time.Millisecond)

	guard.Lock()
	defer guard.Unlock()

	if opens != 0 {
		t.Errorf("a zero-delta scroll opened %d sessions, want none", opens)
	}
}

func TestAnimator_Stop(t *testing.T) {
	session := &fakeScrollSession{}
	animator := New(
		func(_ action.Modifiers) (Session, error) { return session, nil },
		testMaxUnits,
	)

	// Long enough that Stop is called mid-animation.
	animator.Animate(0, -1000, 0, 40, 400, 1.0)

	waitFor(t, func() bool {
		session.mu.Lock()
		defer session.mu.Unlock()

		return len(session.chunks) > 0
	})

	animator.Stop()

	waitFor(t, func() bool { return session.isClosed() })

	_, before := session.traveled()

	time.Sleep(60 * time.Millisecond)

	if _, after := session.traveled(); after != before {
		t.Errorf("the animation traveled %v more after Stop; it should have ended", after-before)
	}
}

func TestAnimator_AnimateFailedChunk(t *testing.T) {
	session := &fakeScrollSession{injectErr: derrors.New(derrors.CodeActionFailed, "gone")}
	animator := New(
		func(_ action.Modifiers) (Session, error) { return session, nil },
		testMaxUnits,
	)

	t.Cleanup(animator.Stop)

	animator.Animate(0, -1000, 0, 20, 400, 1.0)

	waitFor(t, func() bool { return session.isClosed() })

	session.mu.Lock()
	defer session.mu.Unlock()

	if len(session.chunks) != 1 {
		t.Errorf("the animation injected %d chunks against a failing backend, want 1",
			len(session.chunks))
	}
}

// loggedChunk is one injected chunk and its session's modifier set.
type loggedChunk struct {
	deltaX, deltaY float64
	modifiers      action.Modifiers
}

// scrollLog records every chunk across all sessions. A preempting request
// opens a new session, and the modifier set tells the runs apart.
type scrollLog struct {
	mu     sync.Mutex
	gran   float64
	chunks []loggedChunk
}

func (l *scrollLog) begin(modifiers action.Modifiers) (Session, error) {
	return &loggingScrollSession{log: l, modifiers: modifiers}, nil
}

func (l *scrollLog) traveled() float64 {
	l.mu.Lock()
	defer l.mu.Unlock()

	var total float64

	for _, chunk := range l.chunks {
		total += chunk.deltaY
	}

	return total
}

func (l *scrollLog) traveledWith(modifiers action.Modifiers) float64 {
	l.mu.Lock()
	defer l.mu.Unlock()

	var total float64

	for _, chunk := range l.chunks {
		if chunk.modifiers == modifiers {
			total += chunk.deltaY
		}
	}

	return total
}

func (l *scrollLog) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()

	return len(l.chunks)
}

type loggingScrollSession struct {
	log       *scrollLog
	modifiers action.Modifiers
}

func (s *loggingScrollSession) Granularity() float64 { return s.log.gran }

func (s *loggingScrollSession) Inject(deltaX, deltaY float64) error {
	s.log.mu.Lock()
	defer s.log.mu.Unlock()

	s.log.chunks = append(
		s.log.chunks,
		loggedChunk{deltaX: deltaX, deltaY: deltaY, modifiers: s.modifiers},
	)

	return nil
}

func (s *loggingScrollSession) Close() {}

// Shipped smooth_scroll defaults. The animation runs 180ms (max_duration) and
// held_repeat fires every 50ms. Most of each tick is still unsent when the next
// arrives.
const (
	scrollTestSteps            = 20
	scrollTestMaxDuration      = 180
	scrollTestDurationPerPixel = 1.0
	scrollTestRepeatInterval   = 50 * time.Millisecond
	scrollTestHalfPage         = -500
)

func TestAnimator_AnimateHeldRepeat(t *testing.T) {
	const ticks = 10

	// A continuous backend (Wayland) has granularity 0. The total is exact.
	log := &scrollLog{}
	animator := New(log.begin, testMaxUnits)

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

	want := float64(ticks * scrollTestHalfPage)

	// The last tick is still draining. Wait for it to finish.
	waitFor(t, func() bool { return math.Abs(log.traveled()-want) < 1e-6 })

	if got := log.traveled(); math.Abs(got-want) > 1e-6 {
		t.Errorf("%d held-repeat ticks traveled %v, want %v (the same %d discrete presses)",
			ticks, got, want, ticks)
	}
}

func TestAnimator_AnimateHeldRepeatGranular(t *testing.T) {
	const (
		ticks = 10
		notch = testNotch
	)

	log := &scrollLog{gran: notch}
	animator := New(log.begin, testMaxUnits)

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

	// A half page of 500 px rounds to 17 notches per press.
	const halfPageNotches = 17

	var (
		asked     = float64(ticks * halfPageNotches * notch)
		tolerance = float64(ticks * notch)
	)

	// The last tick is still draining. Wait for the floor. The ceiling always
	// holds.
	waitFor(t, func() bool { return -log.traveled() >= asked-tolerance })

	time.Sleep(60 * time.Millisecond)

	if got := -log.traveled(); got > asked {
		t.Errorf("%d held-repeat ticks traveled %v, more than the %v asked for",
			ticks, got, asked)
	}
}

func TestAnimator_AnimateBoundedBacklog(t *testing.T) {
	const (
		ticks = 15
		// Steady state is ~0.6 of a tick's delta. Four ticks absorbs jitter,
		// and an unbounded backlog (~0.4 per tick) still crosses it.
		maxBacklog = 4 * -scrollTestHalfPage
	)

	log := &scrollLog{}
	animator := New(log.begin, testMaxUnits)

	t.Cleanup(animator.Stop)

	for tick := 1; tick <= ticks; tick++ {
		animator.Animate(
			0,
			scrollTestHalfPage,
			0,
			scrollTestSteps,
			scrollTestMaxDuration,
			scrollTestDurationPerPixel,
		)
		time.Sleep(scrollTestRepeatInterval)

		backlog := -(float64(tick*scrollTestHalfPage) - log.traveled())
		if backlog > maxBacklog {
			t.Fatalf("after %d ticks %v pixels are still undelivered, more than the %d ceiling: "+
				"the backlog is not converging", tick, backlog, maxBacklog)
		}
	}
}

func TestAnimator_AnimateModifierChange(t *testing.T) {
	const (
		zoom  = -4000
		plain = -100
	)

	log := &scrollLog{}
	animator := New(log.begin, testMaxUnits)

	t.Cleanup(animator.Stop)

	// Long enough that the second request arrives mid animation.
	animator.Animate(0, zoom, action.ModCtrl, 40, 2000, 1.0)

	waitFor(t, func() bool { return log.count() > 0 })

	animator.Animate(0, plain, 0, scrollTestSteps, scrollTestMaxDuration, 1.0)

	waitFor(t, func() bool { return math.Abs(log.traveledWith(0)-plain) < 1e-6 })

	// Give the animator time to overshoot before asserting.
	time.Sleep(50 * time.Millisecond)

	if got := log.traveledWith(0); math.Abs(got-plain) > 1e-6 {
		t.Errorf("the unmodified scroll traveled %v, want exactly %d — "+
			"the canceled zoom's remainder leaked into it", got, plain)
	}

	if got := log.traveledWith(action.ModCtrl); got == zoom {
		t.Errorf("the zoom traveled its full %v; the plain scroll was supposed to cancel it", got)
	}
}

func TestAnimator_AnimateReversal(t *testing.T) {
	const stride = 600

	log := &scrollLog{}
	animator := New(log.begin, testMaxUnits)

	t.Cleanup(animator.Stop)

	// Long enough that the reversal arrives mid animation.
	animator.Animate(0, -stride, 0, 40, 2000, 1.0)

	waitFor(t, func() bool { return log.count() > 0 })

	if got := log.traveled(); got >= 0 {
		t.Fatalf("the first animation traveled %v before the reversal, want some downward travel",
			got)
	}

	animator.Animate(0, stride, 0, 40, 2000, 1.0)

	waitFor(t, func() bool { return math.Abs(log.traveled()) < 1e-6 })

	// Give the animator time to overshoot before trusting the zero.
	time.Sleep(80 * time.Millisecond)

	if got := log.traveled(); math.Abs(got) > 1e-6 {
		t.Errorf("a scroll of -%d reversed by +%d netted %v, want 0", stride, stride, got)
	}
}

// A queued scroll lands whole before the scroll sent during it, as an
// unanimated scroll would.
func TestAnimator_Queue(t *testing.T) {
	const stride = 600

	log := &scrollLog{}
	animator := New(log.begin, testMaxUnits)

	t.Cleanup(animator.Stop)

	animator.Queue(0, -stride, 0, 40, 400, 1.0)

	waitFor(t, func() bool { return log.count() > 0 })

	if !animator.Busy() {
		t.Fatal("Busy() = false during a queued scroll, want true")
	}

	animator.Queue(0, stride/2, 0, 1, 9, 1.0)

	waitFor(t, func() bool { return math.Abs(log.traveled()+stride/2) < 1e-6 })

	log.mu.Lock()
	lowest, sum := 0.0, 0.0

	for _, chunk := range log.chunks {
		sum += chunk.deltaY
		lowest = min(lowest, sum)
	}
	log.mu.Unlock()

	if math.Abs(lowest+stride) > 1e-6 {
		t.Errorf("the queued scroll reached %v before the next one, want -%d", lowest, stride)
	}
}

func TestAnimator_EnqueueLocked(t *testing.T) {
	tests := []struct {
		name      string
		queuedMod action.Modifiers
		nextMod   action.Modifiers
		wantY     float64
	}{
		{name: "same modifiers compose", queuedMod: 0, nextMod: 0, wantY: -80},
		{
			name:      "same non-zero modifiers compose",
			queuedMod: action.ModCtrl,
			nextMod:   action.ModCtrl,
			wantY:     -80,
		},
		{name: "different modifiers replace", queuedMod: action.ModCtrl, nextMod: 0, wantY: -50},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// No worker consumes the channel, so this never runs.
			animator := New(
				func(_ action.Modifiers) (Session, error) {
					return &fakeScrollSession{}, nil
				},
				testMaxUnits,
			)
			animator.reqCh = make(chan scrollRequest, 1)

			animator.enqueueLocked(scrollRequest{deltaY: -30, modifiers: test.queuedMod})
			animator.enqueueLocked(scrollRequest{deltaY: -50, modifiers: test.nextMod})

			select {
			case got := <-animator.reqCh:
				if got.deltaY != test.wantY {
					t.Errorf("queued request deltaY = %v, want %v", got.deltaY, test.wantY)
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
				t.Fatalf("a second request (%v) survived the coalesce", extra.deltaY)
			default:
			}
		})
	}
}

// waitFor polls until condition holds, or fails after a timeout.
func waitFor(t *testing.T, condition func() bool) {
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

// testWheelUnit is the Windows granularity, a quarter pixel (WHEEL_DELTA 120
// per 30 px notch). Windows has no per request cap.
const testWheelUnit = 0.25

func TestAnimator_StopTakenRequest(t *testing.T) {
	var (
		guard sync.Mutex
		opens int
	)

	animator := New(func(_ action.Modifiers) (Session, error) {
		guard.Lock()
		opens++
		guard.Unlock()

		return &fakeScrollSession{}, nil
	}, testMaxUnits)

	// Hold the fence so the worker takes the request and waits before opening a
	// session.
	animator.injectSem <- struct{}{}

	animator.Animate(0, -300, action.ModCtrl, 6, 30, 0.1)

	waitFor(t, func() bool {
		animator.mu.Lock()
		defer animator.mu.Unlock()

		return animator.reqCh != nil && len(animator.reqCh) == 0
	})

	stopped := make(chan struct{})

	go func() {
		animator.Stop()
		close(stopped)
	}()

	waitFor(t, func() bool {
		animator.mu.Lock()
		defer animator.mu.Unlock()

		return animator.stopCh == nil
	})

	<-animator.injectSem

	<-stopped

	time.Sleep(20 * time.Millisecond)

	guard.Lock()
	defer guard.Unlock()

	if opens != 0 {
		t.Errorf("a request taken before Stop opened %d sessions, want none", opens)
	}
}
