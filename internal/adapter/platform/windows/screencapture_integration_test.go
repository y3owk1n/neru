//go:build integration && windows

package windows

import (
	"context"
	"fmt"
	"image"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Real GDI capture tests. They need an interactive desktop and skip in a
// session-0 service.
// Run with: go test -tags=integration ./internal/adapter/platform/windows/

// dpiAwarenessContextPerMonitorV2 is DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2.
const dpiAwarenessContextPerMonitorV2 = ^uintptr(3) // (DPI_AWARENESS_CONTEXT)-4

// captureTestDPIOnce makes the test process per-monitor-v2 DPI aware like the
// shipped exe's manifest. Without it the mixed-DPI test passes trivially. A
// failed call means it was already set.
var captureTestDPIOnce = sync.OnceFunc(func() {
	proc := user32.NewProc("SetProcessDpiAwarenessContext")
	if proc.Find() != nil {
		return
	}

	discardCall(proc.Call(dpiAwarenessContextPerMonitorV2))
})

// paintedOverlay opens the overlay and presents one opaque rectangle, skipping
// when there's no desktop.
func paintedOverlay(t *testing.T, rect image.Rectangle, argb uint32) *OverlayWindow {
	t.Helper()
	captureTestDPIOnce()

	overlay, err := NewOverlayWindow()
	if err != nil {
		msg := err.Error()
		if strings.Contains(msg, "interactive") ||
			strings.Contains(msg, "CreateWindowExW") ||
			strings.Contains(msg, "RegisterClassExW") {
			t.Skipf("skipping: capture needs an interactive desktop (%v)", err)
		}

		t.Fatalf("NewOverlayWindow: %v", err)
	}

	t.Cleanup(overlay.Destroy)

	overlay.Show()
	overlay.Clear()
	overlay.FillRect(rect, argb)

	flushErr := overlay.Flush()
	if flushErr != nil {
		t.Fatalf("Flush: %v", flushErr)
	}

	// Give the compositor a vblank or two before reading back.
	time.Sleep(100 * time.Millisecond)

	return overlay
}

func TestBitBltRegion_KnownColor(t *testing.T) {
	screen, err := activeScreenBounds()
	if err != nil {
		t.Skipf("no active screen: %v", err)
	}

	painted := image.Rect(screen.Min.X+40, screen.Min.Y+40, screen.Min.X+140, screen.Min.Y+140)
	paintedOverlay(t, painted, 0xFF10C040)

	img, err := bitBltRegion(painted)
	if err != nil {
		t.Fatalf("bitBltRegion(%v): %v", painted, err)
	}

	if img.Rect != image.Rect(0, 0, painted.Dx(), painted.Dy()) {
		t.Fatalf("captured %v for a %v region, want bounds starting at (0, 0)", img.Rect, painted)
	}

	if img.Stride != img.Rect.Dx()*bytesPerPixel {
		t.Errorf(
			"stride is %d for a %d-wide image; expected tightly packed",
			img.Stride,
			img.Rect.Dx(),
		)
	}

	r, g, b, a := img.At(painted.Dx()/2, painted.Dy()/2).RGBA()
	got := [4]uint32{r >> 8, g >> 8, b >> 8, a >> 8}

	want := [4]uint32{0x10, 0xC0, 0x40, 0xFF}
	for channel := range want {
		if got[channel] != want[channel] {
			t.Fatalf("center pixel is %v, want %v (the overlay painted 0xFF10C040)", got, want)
		}
	}
}

func TestCaptureScreenRegion_ExcludesOwnWindows(t *testing.T) {
	if !CaptureExcludesOwnWindows() {
		t.Skip("skipping: leaving windows out of a capture needs Windows 10 version 2004")
	}

	screen, err := activeScreenBounds()
	if err != nil {
		t.Skipf("no active screen: %v", err)
	}

	painted := image.Rect(screen.Min.X+40, screen.Min.Y+40, screen.Min.X+140, screen.Min.Y+140)

	background, err := bitBltRegion(painted)
	if err != nil {
		t.Fatalf("bitBltRegion(%v): %v", painted, err)
	}

	paintedOverlay(t, painted, 0xFFFF00FF)

	var rawElapsed, elapsed time.Duration

	for round := range 20 {
		rawStart := time.Now()

		raw, err := bitBltRegion(painted)
		rawElapsed += time.Since(rawStart)

		if err != nil {
			t.Fatalf("bitBltRegion(%v): %v", painted, err)
		}

		if !isMagenta(raw) {
			t.Fatalf(
				"round %d: the raw copy does not show the painted overlay, so the check below means nothing",
				round,
			)
		}

		start := time.Now()

		img, err := CaptureScreenRegion(context.Background(), painted)
		if err != nil {
			t.Fatalf("CaptureScreenRegion(%v): %v", painted, err)
		}

		elapsed += time.Since(start)

		if share := sameShare(img, background); share < 0.9 {
			t.Fatalf(
				"round %d: only %.2f of the capture matches what is behind the overlay",
				round,
				share,
			)
		}
	}

	t.Logf("a capture took %v on average with the overlay left out, against %v for the raw copy",
		elapsed/20, rawElapsed/20)
}

func TestWithOwnWindowsExcluded_MidCapture(t *testing.T) {
	if !CaptureExcludesOwnWindows() {
		t.Skip("skipping: leaving windows out of a capture needs Windows 10 version 2004")
	}

	screen, err := activeScreenBounds()
	if err != nil {
		t.Skipf("no active screen: %v", err)
	}

	painted := image.Rect(screen.Min.X+40, screen.Min.Y+40, screen.Min.X+140, screen.Min.Y+140)

	background, err := bitBltRegion(painted)
	if err != nil {
		t.Fatalf("bitBltRegion(%v): %v", painted, err)
	}

	overlay := paintedOverlay(t, painted, 0xFFFF00FF)
	overlay.Hide()
	time.Sleep(100 * time.Millisecond)

	img, err := withOwnWindowsExcluded(context.Background(), func() (*image.RGBA, error) {
		overlay.Show()
		discardCall(procDwmFlush.Call())
		time.Sleep(100 * time.Millisecond)

		return bitBltRegion(painted)
	})
	if err != nil {
		t.Fatalf("capture: %v", err)
	}

	raw, err := bitBltRegion(painted)
	if err != nil {
		t.Fatalf("bitBltRegion(%v): %v", painted, err)
	}

	if !isMagenta(raw) {
		t.Fatal("the overlay did not come back on screen, so the check below means nothing")
	}

	if share := sameShare(img, background); share < 0.9 {
		t.Fatalf(
			"only %.2f of the capture matches what is behind the overlay shown during it",
			share,
		)
	}
}

// isMagenta reports whether the center of img is the opaque magenta the
// exclusion tests paint.
func isMagenta(img *image.RGBA) bool {
	pixel := img.RGBAAt(img.Rect.Dx()/2, img.Rect.Dy()/2)

	return pixel.R == 0xFF && pixel.G == 0x00 && pixel.B == 0xFF
}

// sameShare is the share of pixels in got within a few levels of want on every
// channel.
func sameShare(got, want *image.RGBA) float64 {
	const tolerance = 8

	near := func(a, b uint8) bool {
		return max(a, b)-min(a, b) <= tolerance
	}

	var same, total int

	for y := got.Rect.Min.Y; y < got.Rect.Max.Y; y++ {
		for x := got.Rect.Min.X; x < got.Rect.Max.X; x++ {
			total++

			g, w := got.RGBAAt(x, y), want.RGBAAt(x, y)
			if near(g.R, w.R) && near(g.G, w.G) && near(g.B, w.B) {
				same++
			}
		}
	}

	return float64(same) / float64(total)
}

func TestSetOwnWindowsHiddenFromCapture_EveryCapture(t *testing.T) {
	if !CaptureExcludesOwnWindows() {
		t.Skip("skipping: leaving windows out of a capture needs Windows 10 version 2004")
	}

	screen, err := activeScreenBounds()
	if err != nil {
		t.Skipf("no active screen: %v", err)
	}

	painted := image.Rect(screen.Min.X+40, screen.Min.Y+40, screen.Min.X+140, screen.Min.Y+140)

	background, err := bitBltRegion(painted)
	if err != nil {
		t.Fatalf("bitBltRegion(%v): %v", painted, err)
	}

	err = SetOwnWindowsHiddenFromCapture(true)
	if err != nil {
		t.Fatalf("SetOwnWindowsHiddenFromCapture(true): %v", err)
	}

	t.Cleanup(func() {
		err := SetOwnWindowsHiddenFromCapture(false)
		if err != nil {
			t.Errorf("SetOwnWindowsHiddenFromCapture(false): %v", err)
		}
	})

	paintedOverlay(t, painted, 0xFFFF00FF)

	for _, step := range []string{"opened while hidden", "after a capture"} {
		raw, err := bitBltRegion(painted)
		if err != nil {
			t.Fatalf("bitBltRegion(%v): %v", painted, err)
		}

		if share := sameShare(raw, background); share < 0.9 {
			t.Fatalf(
				"%s: only %.2f of the raw copy matches what is behind the overlay",
				step, share,
			)
		}

		_, err = CaptureScreenRegion(context.Background(), painted)
		if err != nil {
			t.Fatalf("CaptureScreenRegion(%v): %v", painted, err)
		}
	}

	err = SetOwnWindowsHiddenFromCapture(false)
	if err != nil {
		t.Fatalf("SetOwnWindowsHiddenFromCapture(false): %v", err)
	}

	discardCall(procDwmFlush.Call())
	time.Sleep(100 * time.Millisecond)

	raw, err := bitBltRegion(painted)
	if err != nil {
		t.Fatalf("bitBltRegion(%v): %v", painted, err)
	}

	if !isMagenta(raw) {
		t.Fatal("the overlay did not come back into the raw copy once hiding was off")
	}
}

func TestSetOwnWindowsHiddenFromCapture_AlreadyShown(t *testing.T) {
	if !CaptureExcludesOwnWindows() {
		t.Skip("skipping: leaving windows out of a capture needs Windows 10 version 2004")
	}

	screen, err := activeScreenBounds()
	if err != nil {
		t.Skipf("no active screen: %v", err)
	}

	painted := image.Rect(screen.Min.X+40, screen.Min.Y+40, screen.Min.X+140, screen.Min.Y+140)

	background, err := bitBltRegion(painted)
	if err != nil {
		t.Fatalf("bitBltRegion(%v): %v", painted, err)
	}

	paintedOverlay(t, painted, 0xFFFF00FF)

	raw, err := bitBltRegion(painted)
	if err != nil {
		t.Fatalf("bitBltRegion(%v): %v", painted, err)
	}

	if !isMagenta(raw) {
		t.Fatal("the raw copy does not show the painted overlay, so the check below means nothing")
	}

	err = SetOwnWindowsHiddenFromCapture(true)
	if err != nil {
		t.Fatalf("SetOwnWindowsHiddenFromCapture(true): %v", err)
	}

	t.Cleanup(func() {
		err := SetOwnWindowsHiddenFromCapture(false)
		if err != nil {
			t.Errorf("SetOwnWindowsHiddenFromCapture(false): %v", err)
		}
	})

	raw, err = bitBltRegion(painted)
	if err != nil {
		t.Fatalf("bitBltRegion(%v): %v", painted, err)
	}

	if share := sameShare(raw, background); share < 0.9 {
		t.Fatalf(
			"only %.2f of the copy right after hiding matches what is behind the overlay",
			share,
		)
	}
}

func TestCaptureScreenRegion_Concurrent(t *testing.T) {
	if !CaptureExcludesOwnWindows() {
		t.Skip("skipping: leaving windows out of a capture needs Windows 10 version 2004")
	}

	screen, err := activeScreenBounds()
	if err != nil {
		t.Skipf("no active screen: %v", err)
	}

	painted := image.Rect(screen.Min.X+40, screen.Min.Y+40, screen.Min.X+140, screen.Min.Y+140)
	paintedOverlay(t, painted, 0xFFFF00FF)

	var (
		wait     sync.WaitGroup
		failedMu sync.Mutex
		failed   []string
	)

	report := func(message string) {
		failedMu.Lock()
		defer failedMu.Unlock()

		failed = append(failed, message)
	}

	for capturer := range 2 {
		wait.Go(func() {
			for round := range 10 {
				img, captureErr := CaptureScreenRegion(context.Background(), painted)
				if captureErr != nil {
					report(captureErr.Error())

					return
				}

				if isMagenta(img) {
					report(fmt.Sprintf("capturer %d round %d read the overlay", capturer, round))
				}
			}
		})
	}

	wait.Wait()

	if len(failed) > 0 {
		t.Fatalf("concurrent captures: %v", failed)
	}
}

// TestCaptureScreenRegion_NoOverlayWait matters because
// captures can run under the mode handler's lock.
func TestCaptureScreenRegion_NoOverlayWait(t *testing.T) {
	if !CaptureExcludesOwnWindows() {
		t.Skip("skipping: leaving windows out of a capture needs Windows 10 version 2004")
	}

	screen, err := activeScreenBounds()
	if err != nil {
		t.Skipf("no active screen: %v", err)
	}

	painted := image.Rect(screen.Min.X+40, screen.Min.Y+40, screen.Min.X+140, screen.Min.Y+140)
	paintedOverlay(t, painted, 0xFFFF00FF)

	parked := make(chan struct{})
	release := make(chan struct{})

	postOnOverlayUI(func() {
		close(parked)
		<-release
	})

	<-parked

	defer close(release)

	done := make(chan error, 1)

	go func() {
		_, captureErr := CaptureScreenRegion(context.Background(), painted)
		done <- captureErr
	}()

	select {
	case captureErr := <-done:
		if captureErr != nil {
			t.Fatalf("CaptureScreenRegion: %v", captureErr)
		}
	case <-time.After(time.Second):
		t.Fatal("the capture waited on the parked overlay thread")
	}
}

// TestCaptureScreenRegion_MatchesMonitors expects both sizes in
// physical pixels, which needs per-monitor-v2 DPI awareness.
func TestCaptureScreenRegion_MatchesMonitors(t *testing.T) {
	captureTestDPIOnce()

	monitors, err := enumerateMonitors()
	if err != nil {
		t.Skipf("no monitors: %v", err)
	}

	for _, monitor := range monitors {
		img, captureErr := CaptureScreenRegion(context.Background(), monitor.bounds)
		if captureErr != nil {
			if strings.Contains(captureErr.Error(), "interactive desktop") {
				t.Skipf("skipping: %v", captureErr)
			}

			t.Fatalf("capturing monitor %v: %v", monitor.bounds, captureErr)
		}

		if img.Rect.Dx() != monitor.bounds.Dx() || img.Rect.Dy() != monitor.bounds.Dy() {
			t.Errorf(
				"monitor %v captured as %v; the frame must match the bounds EnumDisplayMonitors reports",
				monitor.bounds,
				img.Rect,
			)
		}
	}
}

func TestCaptureScreenRegion_ZeroRegion(t *testing.T) {
	captureTestDPIOnce()

	screen, err := activeScreenBounds()
	if err != nil {
		t.Skipf("no active screen: %v", err)
	}

	img, err := CaptureScreenRegion(context.Background(), image.Rectangle{})
	if err != nil {
		if strings.Contains(err.Error(), "interactive desktop") {
			t.Skipf("skipping: %v", err)
		}

		t.Fatalf("CaptureScreenRegion(zero): %v", err)
	}

	if img.Rect.Dx() != screen.Dx() || img.Rect.Dy() != screen.Dy() {
		t.Errorf("zero region captured %v, want the active screen %v", img.Rect, screen)
	}
}

func TestCaptureScreenRegion_OffScreen(t *testing.T) {
	tests := []struct {
		name   string
		region image.Rectangle
	}{
		{name: "far off screen", region: image.Rect(1_000_000, 1_000_000, 1_000_100, 1_000_100)},
		{name: "degenerate", region: image.Rect(10, 10, 10, 50)},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			img, err := CaptureScreenRegion(context.Background(), testCase.region)
			if err == nil {
				t.Fatalf("capturing %v succeeded, returning %v", testCase.region, img.Rect)
			}

			if img != nil {
				t.Error("a refused capture returned an image alongside its error")
			}
		})
	}
}

func TestClipToScreen_KeepsOnScreen(t *testing.T) {
	captureTestDPIOnce()

	desktop := windows.GetDesktopWindow()
	if desktop == 0 {
		t.Skip("no desktop window")
	}

	var rect windows.Rect

	ret, _, _ := procGetWindowRect.Call(uintptr(desktop), uintptr(unsafe.Pointer(&rect)))
	if ret == 0 {
		t.Skip("GetWindowRect on the desktop window failed")
	}

	screen, err := virtualScreenBounds()
	if err != nil {
		t.Skipf("no monitors: %v", err)
	}

	overhanging := rectToImage(rect).Inset(-8)

	clipped, found, err := clipToScreen(overhanging)
	if err != nil {
		t.Fatalf("clipToScreen: %v", err)
	}

	if !found {
		t.Fatal("clipToScreen reported no window for the desktop")
	}

	if !clipped.In(screen) {
		t.Errorf("clipped %v to %v, which still leaves the screen %v", overhanging, clipped, screen)
	}
}
