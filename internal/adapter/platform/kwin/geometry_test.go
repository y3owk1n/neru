//go:build linux

package kwin

import (
	"errors"
	"image"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"go.uber.org/zap"
)

// initialGeneration is the generation before any compositor change. An attempt
// started before one has it.
const initialGeneration = 0

// errTestInstallFailed is a generic install failure. It differs from
// errKWinAbsent so the test can check the caller gets the cause unchanged.
var errTestInstallFailed = errors.New("the session bus refused the connection")

func TestGeometry_BoundsBeforeUpdate(t *testing.T) {
	geometry := newGeometry(zap.NewNop())

	rect, ok, err := geometry.Bounds()
	if ok || err != nil {
		t.Fatalf("Bounds() on a fresh bridge = (%v, %v, %v), want (empty, false, nil)",
			rect, ok, err)
	}
}

func TestGeometry_BadPayloads(t *testing.T) {
	good := image.Rect(100, 50, 900, 650)

	payloads := []struct {
		name    string
		payload string
	}{
		{"too few fields", "100,50,800"},
		{"non-numeric origin", "x,50,800,600,konsole"},
		{"non-numeric size", "100,50,wide,600,konsole"},
		{"zero width", "100,50,0,600,konsole"},
		{"negative height", "100,50,800,-600,konsole"},
		{"empty", ""},
	}

	for _, testCase := range payloads {
		t.Run(testCase.name, func(t *testing.T) {
			geometry := newGeometry(zap.NewNop())

			dbusErr := geometry.UpdateActiveWindow("100,50,800,600,konsole")
			if dbusErr != nil {
				t.Fatalf("UpdateActiveWindow(good payload) returned %v, want nil", dbusErr)
			}

			dbusErr = geometry.UpdateActiveWindow(testCase.payload)
			if dbusErr != nil {
				t.Fatalf("UpdateActiveWindow returned %v; malformed pushes are dropped, "+
					"not reported back to KWin", dbusErr)
			}

			rect, ok, err := geometry.Bounds()
			if !ok || err != nil || rect != good {
				t.Errorf("after %q Bounds() = (%v, %v, %v), want the previous %v",
					testCase.payload, rect, ok, err, good)
			}
		})
	}
}

func TestGeometry_NoResourceClass(t *testing.T) {
	geometry := newGeometry(zap.NewNop())

	_ = geometry.UpdateActiveWindow("0,0,1920,1080")

	rect, ok, err := geometry.Bounds()
	if !ok || err != nil || rect != image.Rect(0, 0, 1920, 1080) {
		t.Errorf("Bounds() = (%v, %v, %v), want the pushed rectangle", rect, ok, err)
	}
}

// TestGeometry_FocusedIdentity is for #972. The caption is last
// because it can contain commas.
func TestGeometry_FocusedIdentity(t *testing.T) {
	geometry := newGeometry(zap.NewNop())

	_ = geometry.UpdateActiveWindow(
		"100,50,800,600,konsole,konsole,one, two and three — Konsole")

	window, ok, err := geometry.Focused()
	if !ok || err != nil {
		t.Fatalf("Focused() = (%v, %v, %v), want a window", window, ok, err)
	}

	want := Window{
		Rect:  image.Rect(100, 50, 900, 650),
		Class: "konsole",
		Name:  "konsole",
		Title: "one, two and three — Konsole",
	}
	if window != want {
		t.Errorf("Focused() = %+v, want %+v", window, want)
	}
}

func TestGeometry_ClearActiveWindow(t *testing.T) {
	geometry := newGeometry(zap.NewNop())

	_ = geometry.UpdateActiveWindow("100,50,800,600,konsole,konsole,Konsole")

	dbusErr := geometry.ClearActiveWindow("closed")
	if dbusErr != nil {
		t.Fatalf("ClearActiveWindow returned %v, want nil", dbusErr)
	}

	rect, ok, err := geometry.Bounds()
	if ok || err != nil {
		t.Fatalf("Bounds() after a clear = (%v, %v, %v), want (empty, false, nil) — "+
			"nothing is focused, which is an answer and not a failure", rect, ok, err)
	}
}

func TestGeometry_UpdateAfterClear(t *testing.T) {
	geometry := newGeometry(zap.NewNop())

	_ = geometry.UpdateActiveWindow("100,50,800,600,konsole,konsole,Konsole")
	_ = geometry.ClearActiveWindow("desktop")
	_ = geometry.UpdateActiveWindow("10,20,300,400,kate,kate,Kate")

	rect, ok, err := geometry.Bounds()
	if !ok || err != nil || rect != image.Rect(10, 20, 310, 420) {
		t.Errorf("Bounds() = (%v, %v, %v), want the newly pushed rectangle", rect, ok, err)
	}
}

func TestGeometry_BoundsFailedInstall(t *testing.T) {
	geometry := newGeometry(zap.NewNop())

	geometry.endStart(initialGeneration, errTestInstallFailed)

	_, ok, err := geometry.Bounds()
	if ok {
		t.Fatal("Bounds() reported ok after a failed install")
	}

	if !errors.Is(err, errTestInstallFailed) {
		t.Errorf("Bounds() error = %v, want it to carry %v", err, errTestInstallFailed)
	}
}

func TestGeometry_BoundsPrefersLive(t *testing.T) {
	geometry := newGeometry(zap.NewNop())

	geometry.endStart(initialGeneration, errTestInstallFailed)
	_ = geometry.UpdateActiveWindow("10,20,300,400,kate")

	rect, ok, err := geometry.Bounds()
	if !ok || err != nil {
		t.Fatalf("Bounds() = (%v, %v, %v), want the pushed rectangle", rect, ok, err)
	}
}

func TestGeometry_BeginStartRetries(t *testing.T) {
	geometry := newGeometry(zap.NewNop())

	if _, ok := geometry.beginStart(); !ok {
		t.Fatal("the first caller was not allowed to install")
	}

	if _, ok := geometry.beginStart(); ok {
		t.Error("a second caller started a duplicate install while one was in flight")
	}

	geometry.endStart(initialGeneration, errTestInstallFailed)

	if _, ok := geometry.beginStart(); !ok {
		t.Fatal("a failed install was never retried; the daemon would run blind until restart")
	}

	geometry.endStart(initialGeneration, nil)

	if _, ok := geometry.beginStart(); ok {
		t.Error("an installed script was reinstalled")
	}
}

func TestGeometry_RetryClearsReason(t *testing.T) {
	geometry := newGeometry(zap.NewNop())

	geometry.beginStart()
	geometry.endStart(initialGeneration, errTestInstallFailed)

	geometry.beginStart()
	geometry.endStart(initialGeneration, nil)

	_, ok, err := geometry.Bounds()
	if ok || err != nil {
		t.Fatalf("Bounds() after a successful retry = (%v, %v), want (false, nil) — "+
			"installed, with nothing reported yet", ok, err)
	}
}

func TestGeometry_RunInstallRetries(t *testing.T) {
	geometry := newGeometry(zap.NewNop())

	attempts := 0
	install := func() error {
		attempts++
		if attempts < 3 {
			return errTestInstallFailed
		}

		return nil
	}

	generation, _ := geometry.beginStart()
	geometry.runInstall(generation, install, 0)

	if attempts != 3 {
		t.Fatalf(
			"install ran %d times, want 3 — a failed attempt must be retried on its own",
			attempts,
		)
	}

	_, ok, err := geometry.Bounds()
	if ok || err != nil {
		t.Fatalf("Bounds() after a successful retry = (%v, %v), want (false, nil)", ok, err)
	}

	if _, ok := geometry.beginStart(); ok {
		t.Error("an installed script was reinstalled")
	}
}

func TestGeometry_RunInstallGivesUp(t *testing.T) {
	geometry := newGeometry(zap.NewNop())

	attempts := 0
	install := func() error {
		attempts++

		return errTestInstallFailed
	}

	generation, _ := geometry.beginStart()
	geometry.runInstall(generation, install, 0)

	if attempts != installRetries+1 {
		t.Fatalf("install ran %d times, want %d", attempts, installRetries+1)
	}

	_, ok, err := geometry.Bounds()
	if ok || !errors.Is(err, errTestInstallFailed) {
		t.Fatalf("Bounds() = (%v, %v), want the recorded reason", ok, err)
	}

	if _, ok := geometry.beginStart(); !ok {
		t.Error("a bounded retry that gave up also stopped the next caller from trying")
	}
}

func TestGeometry_RunInstallEachFailure(t *testing.T) {
	geometry := newGeometry(zap.NewNop())

	var duringBackoff error

	attempts := 0
	install := func() error {
		attempts++
		if attempts > 1 {
			_, _, duringBackoff = geometry.Bounds()

			return nil
		}

		return errTestInstallFailed
	}

	generation, _ := geometry.beginStart()
	geometry.runInstall(generation, install, 0)

	if !errors.Is(duringBackoff, errTestInstallFailed) {
		t.Errorf("Bounds() between attempts = %v, want the failure already recorded", duringBackoff)
	}
}

func TestShared_ReturnsOneBridge(t *testing.T) {
	first := Shared(zap.NewNop())
	second := Shared(nil)

	if first != second {
		t.Fatal("Shared() handed out two caches; KDE geometry must have one source")
	}
}

func TestGeometry_OwnerChannelCloses(t *testing.T) {
	geometry := newGeometry(nil)

	installs := make(chan struct{}, 1)
	geometry.installer = func() error {
		installs <- struct{}{}

		return errKWinAbsent
	}

	pushErr := geometry.UpdateActiveWindow("1,2,3,4,konsole,konsole,shell")
	if pushErr != nil {
		t.Fatal(pushErr)
	}

	signals := make(chan *dbus.Signal)
	close(signals)

	geometry.serveOwnerChanges(nil, signals)

	select {
	case <-installs:
	case <-time.After(5 * time.Second):
		t.Fatal("no install attempt followed the closed channel")
	}

	_, ok, err := geometry.Focused()
	if ok || err == nil {
		t.Fatalf(
			"Focused() after the channel closed = (ok=%v, err=%v), want the cache emptied with a reason",
			ok,
			err,
		)
	}
}

func TestGeometry_ReplacedConnection(t *testing.T) {
	geometry := newGeometry(nil)
	geometry.installer = func() error {
		t.Error("a retired watcher scheduled an install")

		return nil
	}

	pushErr := geometry.UpdateActiveWindow("1,2,3,4,konsole,konsole,shell")
	if pushErr != nil {
		t.Fatal(pushErr)
	}

	geometry.conn = &dbus.Conn{}

	signals := make(chan *dbus.Signal)
	close(signals)

	geometry.serveOwnerChanges(nil, signals)

	_, ok, err := geometry.Focused()
	if !ok || err != nil {
		t.Fatalf(
			"Focused() after a retired watcher's channel closed = (ok=%v, err=%v), want the cache untouched",
			ok,
			err,
		)
	}
}
