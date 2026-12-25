//go:build integration && linux && cgo

package linux

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"os"
	"os/exec"
	"regexp"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform"
)

var xrandrCurrentSize = regexp.MustCompile(`current \d+ x \d+`)

// setScreenSize asks the X server for a root window of size through xrandr.
// Xvfb has one size. Xephyr -resizeable has several, including 800x600.
func setScreenSize(ctx context.Context, size image.Point) error {
	sizeArg := fmt.Sprintf("%dx%d", size.X, size.Y)

	out, err := exec.CommandContext(ctx, "xrandr", "-s", sizeArg).CombinedOutput()
	if err != nil {
		return fmt.Errorf("xrandr -s %s: %w: %s", sizeArg, err, out)
	}

	return nil
}

// currentScreenSize reads the root window size from xrandr, skipping the test
// when it can't.
func currentScreenSize(t *testing.T) image.Point {
	t.Helper()

	out, err := exec.CommandContext(t.Context(), "xrandr", "--query").Output()
	if err != nil {
		t.Skipf("skipping: xrandr: %v", err)
	}

	match := xrandrCurrentSize.Find(out)
	if match == nil {
		t.Skipf("skipping: no current screen size in xrandr output: %s", out)
	}

	var size image.Point

	_, err = fmt.Sscanf(string(match), "current %d x %d", &size.X, &size.Y)
	if err != nil {
		t.Fatalf("parsing the screen size: %v", err)
	}

	return size
}

// Desktop tier and single monitor only, since xrandr -s can't restore a
// multi-monitor size. Run it in a nested Xephyr -resizeable.
func TestManagerResizeToActiveScreen(t *testing.T) {
	if os.Getenv("NERU_DESKTOP_TESTS") == "" {
		t.Skip("skipping desktop-driving test; run `just test-desktop` to include it")
	}

	if platform.DetectLinuxBackend() != platform.BackendX11 {
		t.Skip("skipping: needs an X11 session")
	}

	monitors, err := exec.CommandContext(t.Context(), "xrandr", "--listmonitors").Output()
	if err != nil {
		t.Skipf("skipping: xrandr: %v", err)
	}

	if !bytes.HasPrefix(monitors, []byte("Monitors: 1\n")) {
		t.Skip("skipping: resizes the screen, which is undone reliably on one monitor only")
	}

	full := currentScreenSize(t)

	small := image.Pt(800, 600)
	if full.X <= small.X || full.Y <= small.Y {
		t.Skipf("skipping: the screen is %v, not larger than %v", full, small)
	}

	err = setScreenSize(t.Context(), small)
	if err != nil {
		t.Skipf("skipping: the X server cannot shrink the screen: %v", err)
	}

	// t.Context is canceled before cleanups run.
	t.Cleanup(func() {
		restoreErr := setScreenSize(context.Background(), full)
		if restoreErr != nil {
			t.Errorf("restoring the screen size: %v", restoreErr)
		}
	})

	// xrandr reports success even when a window manager keeps the nested server at
	// its old size. The test would then pass without the fix.
	if shrunk := currentScreenSize(t); shrunk != small {
		t.Skipf("skipping: the screen stayed %v after asking for %v", shrunk, small)
	}

	mgr := NewOverlayManager(zap.NewNop())
	if mgr == nil || mgr.x11 == nil {
		t.Skip("skipping: no X11 overlay on this display")
	}

	t.Cleanup(mgr.Destroy)

	err = setScreenSize(t.Context(), full)
	if err != nil {
		t.Fatalf("growing the screen back: %v", err)
	}

	corner := image.Rect(full.X-200, full.Y-200, full.X, full.Y)
	paintRect(t, mgr, corner)

	backend := platform.DetectLinuxBackend().String()
	region := corner.Inset(50)

	if share := magentaShare(rawCapture(t, mgr, backend, region)); share < 0.9 {
		t.Fatalf("only %.2f of a rectangle painted past the startup size shows", share)
	}
}
