package heldmotion_test

import (
	"context"
	"image"
	"sync"
	"testing"
	"time"

	"github.com/y3owk1n/neru/internal/app/heldmotion"
	"github.com/y3owk1n/neru/internal/domain/motion"
	"github.com/y3owk1n/neru/internal/ports"
	"github.com/y3owk1n/neru/internal/ports/mocks"
)

type recorder struct {
	mu     sync.Mutex
	points []image.Point
}

func (r *recorder) record(_ context.Context, point image.Point, bypass bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !bypass {
		panic("motion must bypass the jump animator")
	}

	r.points = append(r.points, point)

	return nil
}

func (r *recorder) last() (image.Point, int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.points) == 0 {
		return image.Point{}, 0
	}

	return r.points[len(r.points)-1], len(r.points)
}

func newController(t *testing.T, rec *recorder) *heldmotion.Controller {
	t.Helper()

	// A 10 px step per 10 ms is 1000 px/s, and a multiplier of 1 never ramps.
	return newControllerWithRamp(
		t,
		rec,
		motion.Ramp{Interval: 10 * time.Millisecond, Multiplier: 1},
	)
}

func newControllerWithRamp(t *testing.T, rec *recorder, ramp motion.Ramp) *heldmotion.Controller {
	t.Helper()

	return newGatedController(t, rec, ramp, nil)
}

// newGatedController is newControllerWithRamp with a loop that waits for gate
// to close before its first tick. The loop reads the cursor position before it
// starts ticking, and that read blocks until gate closes. A nil gate never
// blocks.
func newGatedController(
	t *testing.T,
	rec *recorder,
	ramp motion.Ramp,
	gate <-chan struct{},
) *heldmotion.Controller {
	t.Helper()

	start := image.Point{X: 100, Y: 100}
	system := &mocks.MockSystemPort{
		CursorPositionFunc: func(context.Context) (image.Point, error) {
			if gate != nil {
				<-gate
			}

			return start, nil
		},
		ScreensFunc: func(context.Context) ([]ports.Screen, error) { return nil, nil },
		ScreenBoundsFunc: func(context.Context) (image.Rectangle, error) {
			return image.Rect(0, 0, 1000, 1000), nil
		},
		MoveCursorToPointFunc: rec.record,
	}

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	return heldmotion.New(ctx, system, func() motion.Ramp { return ramp }, nil)
}

func TestGroup_Release_OtherGroupsKeysStayHeld(t *testing.T) {
	rec := &recorder{}
	ctrl := newController(t, rec)
	modes, hotkeys := ctrl.Group("modes"), ctrl.Group("hotkeys")

	modes.Press("l", motion.Direction{X: 1}, 10)
	hotkeys.Press("l", motion.Direction{X: 1}, 10)

	modes.ReleaseAll()

	if !hotkeys.IsHeld("l") {
		t.Fatal("releasing one group's keys released another's")
	}

	if modes.IsHeld("l") {
		t.Fatal("ReleaseAll left the group's own key held")
	}

	if hotkeys.Release("j") {
		t.Error("releasing a key never pressed reported held")
	}

	hotkeys.ReleaseAll()
}

func TestGroup_NilIsInert(t *testing.T) {
	var keys *heldmotion.Group

	keys.Press("l", motion.Direction{X: 1}, 10)

	if keys.IsHeld("l") || keys.Release("l") {
		t.Error("nil group reported a held key")
	}

	keys.ReleaseAll()
}

// TestGroup_Press_AfterConcurrentChurnRestartsTheLoop pins the handoff the
// loop relies on. A press racing the last release either joins the running
// loop or starts the next one. Under -race it also covers the held-set
// bookkeeping from several goroutines at once.
func TestGroup_Press_AfterConcurrentChurnRestartsTheLoop(t *testing.T) {
	rec := &recorder{}
	keys := newController(t, rec).Group("test")

	var waitGroup sync.WaitGroup

	for worker := range 8 {
		waitGroup.Go(func() {
			key := string(rune('a' + worker))

			for range 200 {
				keys.Press(key, motion.Direction{X: 1}, 10)
				keys.Release(key)
			}
		})
	}

	waitGroup.Wait()

	if keys.IsHeld("a") {
		t.Fatal("a released key is still held")
	}

	_, before := waitQuiet(t, rec)

	// The churn's taps carry the cursor to the right edge, and a loaded
	// machine can make the press join that loop before its last tick. The
	// press heads left, so it moves either way.
	keys.Press("h", motion.Direction{X: -1}, 10)
	waitMoved(t, rec, before)
	keys.Release("h")
}

// waitMoved blocks until the recorder holds more than before posts. It fails
// the test when no new post arrives within a second.
func waitMoved(t *testing.T, rec *recorder, before int) {
	t.Helper()

	deadline := time.Now().Add(time.Second)

	for {
		if _, after := rec.last(); after > before {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("cursor did not move within a second: still %d posts", before)
		}

		time.Sleep(heldmotion.TickInterval)
	}
}

// waitQuiet blocks until the recorder has seen no new post across a window of
// several ticks, then returns the last post and the count. It fails the test
// when the loop is still posting a second later.
func waitQuiet(t *testing.T, rec *recorder) (image.Point, int) {
	t.Helper()

	deadline := time.Now().Add(time.Second)

	for {
		_, before := rec.last()

		time.Sleep(4 * heldmotion.TickInterval)

		last, after := rec.last()
		if after == before {
			return last, after
		}

		if time.Now().After(deadline) {
			t.Fatalf("cursor still moving after release: %d posts, then %d", before, after)
		}
	}
}

// TestGroup_Release_ShortTapStillTravelsOneStep pins what a stepped binding
// always did on a tap. The key is released before the loop has ticked, and
// the cursor still moves its step.
func TestGroup_Release_ShortTapStillTravelsOneStep(t *testing.T) {
	rec := &recorder{}
	keys := newController(t, rec).Group("test")

	keys.Press("h", motion.Direction{X: -1}, 10)
	keys.Release("h")

	last, count := waitQuiet(t, rec)
	if count == 0 {
		t.Fatal("a tap posted no cursor move")
	}

	if last.X < 88 || last.X > 92 || last.Y != 100 {
		t.Fatalf("tap landed at %v, want about (90, 100)", last)
	}
}

// TestGroup_Release_TapAcrossTicksStillTravelsOneStep pins that a tap the
// glide had begun to move, but not yet a full step, still totals one step.
// The glide is slow enough here that the key is released well short of it.
func TestGroup_Release_TapAcrossTicksStillTravelsOneStep(t *testing.T) {
	rec := &recorder{}
	// A 10 px step per second is 10 px/s.
	keys := newControllerWithRamp(
		t,
		rec,
		motion.Ramp{Interval: time.Second, Multiplier: 1},
	).Group("test")

	keys.Press("h", motion.Direction{X: -1}, 10)
	time.Sleep(60 * time.Millisecond)
	keys.Release("h")

	last, count := waitQuiet(t, rec)
	if count == 0 {
		t.Fatal("a tap posted no cursor move")
	}

	if last.X != 90 || last.Y != 100 {
		t.Fatalf("tap landed at %v, want (90, 100)", last)
	}
}

// TestGroup_Release_CanceledLongHoldOwesNoTap pins that a key held past its
// tap window owes nothing on release, even when it never moved because its
// opposite canceled it.
func TestGroup_Release_CanceledLongHoldOwesNoTap(t *testing.T) {
	rec := &recorder{}
	keys := newController(t, rec).Group("test")

	keys.Press("l", motion.Direction{X: 1}, 10)
	time.Sleep(100 * time.Millisecond)
	keys.Press("h", motion.Direction{X: -1}, 10)
	time.Sleep(100 * time.Millisecond)

	before, _ := rec.last()

	keys.Release("h")
	keys.Release("l")

	last, _ := waitQuiet(t, rec)
	if drift := last.X - before.X; drift < -3 || drift > 3 {
		t.Fatalf("cursor moved from %v to %v after releasing a canceled hold", before, last)
	}
}

// TestGroup_Release_DiagonalTapStillTravelsOneStepPerKey pins that two keys
// tapped together each still travel their step, though each is credited only
// its share of the diagonal and so takes longer to earn it than a lone key.
func TestGroup_Release_DiagonalTapStillTravelsOneStepPerKey(t *testing.T) {
	rec := &recorder{}
	// A 10 px step per 200 ms is 50 px/s. Released at 250 ms, each key has
	// earned about 7 px along its axis.
	keys := newControllerWithRamp(
		t,
		rec,
		motion.Ramp{Interval: 200 * time.Millisecond, Multiplier: 1},
	).
		Group("test")

	keys.Press("l", motion.Direction{X: 1}, 10)
	keys.Press("j", motion.Direction{Y: 1}, 10)
	time.Sleep(250 * time.Millisecond)
	keys.Release("l")
	keys.Release("j")

	last, _ := waitQuiet(t, rec)
	if last.X < 109 || last.X > 111 || last.Y < 109 || last.Y > 111 {
		t.Fatalf("diagonal tap landed at %v, want about (110, 110)", last)
	}
}

// TestGroup_Press_TwoKeysGlideDiagonallyUntilReleased keeps the loop from
// ticking until both keys are pressed and releases both keys under one lock,
// so no tick moves one axis alone and the diagonal comes out exact.
func TestGroup_Press_TwoKeysGlideDiagonallyUntilReleased(t *testing.T) {
	rec := &recorder{}
	gate := make(chan struct{})
	keys := newGatedController(
		t,
		rec,
		motion.Ramp{Interval: 10 * time.Millisecond, Multiplier: 1},
		gate,
	).Group("test")

	keys.Press("l", motion.Direction{X: 1}, 10)
	keys.Press("j", motion.Direction{Y: 1}, 10)
	close(gate)

	// A long hold owes no tap, so release only once the glide has moved.
	waitMoved(t, rec, 0)
	keys.ReleaseAll()

	last, _ := waitQuiet(t, rec)
	if last.X <= 100 || last.Y <= 100 {
		t.Fatalf("last position %v, want down-right of the start", last)
	}

	if last.X != last.Y {
		t.Errorf("diagonal drifted: %v", last)
	}
}
