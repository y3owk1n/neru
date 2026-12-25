//go:build integration && linux

package linux

import (
	"context"
	"image"
	"os"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// These need a live display server (Xvfb or headless wlroots) and are the only
// tests that run the native capture bridges.
//
// Run with: go test -tags=integration ./internal/adapter/platform/linux/

// liveCaptureBackend returns the backend label to capture from, skipping when
// there is none.
//
// Wayland is assumed to be wlroots. This package can't import
// platform.DetectLinuxBackend (cycle) or read desktop env vars (platform/AGENTS.md
// keeps that in backend_linux.go). A wrong guess is harmless. A compositor
// without screencopy, like KWin, returns CodeNotSupported and requireCapture
// skips.
func liveCaptureBackend(t *testing.T) string {
	t.Helper()

	if os.Getenv("WAYLAND_DISPLAY") != "" {
		return backendWaylandWlroots
	}

	if os.Getenv("DISPLAY") != "" {
		return backendX11
	}

	t.Skip("no display server: set DISPLAY or WAYLAND_DISPLAY")

	return ""
}

// requireCapture captures region. Skips when the display server has no capture
// path, fails when it has one that broke.
func requireCapture(t *testing.T, backend string, region image.Rectangle) *image.RGBA {
	t.Helper()

	img, err := CaptureScreenRegion(context.Background(), backend, region)
	if derrors.IsNotSupported(err) {
		t.Skipf("this display server cannot capture: %v", err)
	}

	if err != nil {
		t.Fatalf("CaptureScreenRegion(%s, %v) failed: %v", backend, region, err)
	}

	return img
}

func TestCaptureScreenRegion_ReturnsPixels(t *testing.T) {
	backend := liveCaptureBackend(t)
	img := requireCapture(t, backend, image.Rectangle{})

	if img.Rect.Dx() <= 0 || img.Rect.Dy() <= 0 {
		t.Fatalf("captured an empty image: %v", img.Rect)
	}

	want := img.Rect.Dx() * img.Rect.Dy() * 4
	if len(img.Pix) != want {
		t.Fatalf("captured %d bytes for a %v image, want %d", len(img.Pix), img.Rect, want)
	}

	if img.Stride != img.Rect.Dx()*4 {
		t.Errorf("stride is %d for a %d-wide image; the capture is expected to be tightly packed",
			img.Stride, img.Rect.Dx())
	}

	// Alpha must be opaque. image.RGBA is premultiplied, so anything else renders
	// darker than the screen.
	for offset := 3; offset < len(img.Pix); offset += 4 {
		if img.Pix[offset] != 0xFF {
			t.Fatalf("pixel %d has alpha %d, want 255", offset/4, img.Pix[offset])
		}
	}
}

func TestCaptureScreenRegion_RepeatedUse(t *testing.T) {
	backend := liveCaptureBackend(t)
	full := requireCapture(t, backend, image.Rectangle{})

	regions := []image.Rectangle{
		{},
		image.Rect(0, 0, full.Rect.Dx()/2, full.Rect.Dy()/2),
		image.Rect(0, 0, full.Rect.Dx()/4, full.Rect.Dy()/4),
		{},
	}

	for round := range 2 {
		for index, region := range regions {
			img, err := CaptureScreenRegion(context.Background(), backend, region)
			if err != nil {
				t.Fatalf("round %d region %d (%v): capture %d of this process failed: %v",
					round, index, region, round*len(regions)+index+2, err)
			}

			if img.Rect.Dx() <= 0 || img.Rect.Dy() <= 0 {
				t.Fatalf("round %d region %d (%v): captured an empty %v image",
					round, index, region, img.Rect)
			}
		}
	}
}

func TestCaptureScreenRegion_HonorsRegion(t *testing.T) {
	backend := liveCaptureBackend(t)
	full := requireCapture(t, backend, image.Rectangle{})

	region := image.Rect(0, 0, full.Rect.Dx()/2, full.Rect.Dy()/2)
	part := requireCapture(t, backend, region)

	if part.Rect.Dx() >= full.Rect.Dx() || part.Rect.Dy() >= full.Rect.Dy() {
		t.Fatalf("region capture returned %v for %v, which is not smaller than the whole screen %v",
			part.Rect, region, full.Rect)
	}

	// The frame is never smaller than the logical rect. It can be larger. A
	// scaled Wayland output returns physical pixels.
	if part.Rect.Dx() < region.Dx() || part.Rect.Dy() < region.Dy() {
		t.Errorf("region capture returned %v, smaller than the %v logical region requested",
			part.Rect, region)
	}
}

func TestCaptureScreenRegion_PartlyOffScreen(t *testing.T) {
	backend := liveCaptureBackend(t)
	full := requireCapture(t, backend, image.Rectangle{})

	overhanging := image.Rect(full.Rect.Dx()-10, 0, full.Rect.Dx()+200, 100)

	img, err := CaptureScreenRegion(context.Background(), backend, overhanging)
	if err == nil {
		t.Fatalf("capturing %v, which leaves the screen, succeeded and returned %v",
			overhanging, img.Rect)
	}

	if img != nil {
		t.Error("a partially off-screen capture returned an image alongside its error")
	}
}

func TestCaptureScreenRegion_OffScreen(t *testing.T) {
	backend := liveCaptureBackend(t)

	img, err := CaptureScreenRegion(
		context.Background(),
		backend,
		image.Rect(1_000_000, 1_000_000, 1_000_100, 1_000_100),
	)
	if err == nil {
		t.Fatalf("capturing a region off every screen succeeded, returning %v", img.Rect)
	}

	if img != nil {
		t.Error("an off-screen capture returned an image alongside its error")
	}
}
