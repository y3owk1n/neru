package heldmotion_test

import (
	"context"
	"image"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/y3owk1n/neru/v2/internal/app/heldmotion"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/motion"
	"github.com/y3owk1n/neru/v2/internal/ports"
	"github.com/y3owk1n/neru/v2/internal/ports/mocks"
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

	return newGatedController(t, rec, ramp, nil, 1)
}

// newGatedController is newControllerWithRamp with a loop whose initial
// cursor read blocks until gate closes, on a screen at scale. A nil gate never
// blocks.
func newGatedController(
	t *testing.T,
	rec *recorder,
	ramp motion.Ramp,
	gate <-chan struct{},
	scale float64,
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
		ScreenScaleFunc: func(context.Context, image.Rectangle) (float64, error) {
			return scale, nil
		},
		MoveCursorToPointFunc: rec.record,
	}

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	return heldmotion.New(ctx, system, func() motion.Ramp { return ramp }, nil)
}

func TestGroup_ReleaseOtherGroup(t *testing.T) {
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

func TestGroup_Nil(t *testing.T) {
	var keys *heldmotion.Group

	keys.Press("l", motion.Direction{X: 1}, 10)

	if keys.IsHeld("l") || keys.Release("l") {
		t.Error("nil group reported a held key")
	}

	keys.ReleaseAll()
}

func TestGroup_PressAfterChurn(t *testing.T) {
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

	// The churn moves the cursor right, and under load the press can join that
	// loop before its last tick. Heading left, it moves either way.
	keys.Press("h", motion.Direction{X: -1}, 10)
	waitMoved(t, rec, before)
	keys.Release("h")
}

// waitMoved blocks until the recorder holds more than before posts, failing
// after a second.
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

// waitQuiet blocks until no new post arrives for several ticks, then returns
// the last post and the count. Fails if posts continue past a second.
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

func TestGroup_ShortTap(t *testing.T) {
	rec := &recorder{}
	keys := newController(t, rec).Group("test")

	keys.Press("h", motion.Direction{X: -1}, 10)
	keys.Release("h")
	// A loaded machine can post the tap after waitQuiet's first window.
	waitMoved(t, rec, 0)

	last, _ := waitQuiet(t, rec)
	if last.X < 88 || last.X > 92 || last.Y != 100 {
		t.Fatalf("tap landed at %v, want about (90, 100)", last)
	}
}

// At 200% a step is twice the pixels, so it travels as far as on macOS.
func TestGroup_ShortTapScaled(t *testing.T) {
	rec := &recorder{}
	keys := newGatedController(
		t,
		rec,
		motion.Ramp{Interval: 10 * time.Millisecond, Multiplier: 1},
		nil,
		2,
	).Group("test")

	keys.Press("h", motion.Direction{X: -1}, 10)
	keys.Release("h")
	waitMoved(t, rec, 0)

	last, _ := waitQuiet(t, rec)
	if last.X < 78 || last.X > 82 || last.Y != 100 {
		t.Fatalf("tap landed at %v, want about (80, 100)", last)
	}
}

func TestGroup_TapAcrossTicks(t *testing.T) {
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
	waitMoved(t, rec, 0)

	last, _ := waitQuiet(t, rec)
	if last.X != 90 || last.Y != 100 {
		t.Fatalf("tap landed at %v, want (90, 100)", last)
	}
}

func TestGroup_CanceledLongHold(t *testing.T) {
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

func TestGroup_DiagonalTap(t *testing.T) {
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

func TestGroup_DiagonalGlide(t *testing.T) {
	rec := &recorder{}
	gate := make(chan struct{})
	keys := newGatedController(
		t,
		rec,
		motion.Ramp{Interval: 10 * time.Millisecond, Multiplier: 1},
		gate,
		1,
	).Group("test")

	keys.Press("l", motion.Direction{X: 1}, 10)
	keys.Press("j", motion.Direction{Y: 1}, 10)
	close(gate)

	// A long hold queues no tap. Release only once the glide has moved.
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

// A press whose glide could not start must not move the cursor later.
func TestGroup_TapWithoutCursor(t *testing.T) {
	for _, test := range []struct {
		name string
		// releaseFirst releases the key before the cursor read fails.
		releaseFirst bool
	}{
		{name: "released before the read fails", releaseFirst: true},
		{name: "released after the read fails"},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				rec := &recorder{}
				gate := make(chan struct{})
				system := &mocks.MockSystemPort{
					CursorPositionFunc: func(context.Context) (image.Point, error) {
						<-gate

						return image.Point{}, derrors.New(derrors.CodeActionFailed, "no cursor")
					},
					MoveCursorToPointFunc: rec.record,
				}
				ramp := motion.Ramp{Interval: 10 * time.Millisecond, Multiplier: 1}
				keys := heldmotion.New(
					t.Context(), system, func() motion.Ramp { return ramp }, nil,
				).Group("test")

				keys.Press("h", motion.Direction{X: -1}, 10)

				if test.releaseFirst {
					keys.Release("h")
				}

				close(gate)
				synctest.Wait()
				keys.Release("h")

				system.CursorPositionFunc = func(context.Context) (image.Point, error) {
					return image.Point{X: 100, Y: 100}, nil
				}

				// Only this tap may move the cursor.
				keys.Press("j", motion.Direction{Y: 1}, 10)
				keys.Release("j")
				time.Sleep(time.Second)

				last, _ := rec.last()
				if last.X != 100 || last.Y < 108 || last.Y > 112 {
					t.Fatalf("cursor landed at %v, want about (100, 110)", last)
				}
			})
		})
	}
}
