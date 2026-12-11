//go:build linux

package vision_test

import (
	"context"
	"image"
	"strings"
	"testing"

	platformlinux "github.com/y3owk1n/neru/internal/adapter/platform/linux"
	"github.com/y3owk1n/neru/internal/adapter/vision"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/element"
	"github.com/y3owk1n/neru/internal/ports"
)

// CI has no display and may lack tesseract language data. These tests check
// that each method returns a result or an error, and not both.

func TestVisionAdapter_DetectLinux(t *testing.T) {
	adapter := vision.NewAdapter(nil)

	elements, err := adapter.DetectElements(
		context.Background(),
		image.Rect(0, 0, 100, 100),
		config.DefaultConfig().Hints.Vision,
		false,
	)

	if err != nil && elements != nil {
		t.Errorf("DetectElements returned %d elements alongside its error %v", len(elements), err)
	}

	if err != nil && strings.Contains(err.Error(), "not implemented on Linux") {
		t.Errorf("DetectElements still refuses as unimplemented: %v", err)
	}
}

func TestVisionAdapter_HalvesOffLinux(t *testing.T) {
	cfg := config.DefaultConfig().Hints.Vision
	cfg.DetectText = false
	cfg.DetectRectangles = false

	elements, err := vision.NewAdapter(nil).DetectElements(
		context.Background(),
		image.Rect(0, 0, 100, 100),
		cfg,
		false,
	)
	if err != nil {
		t.Fatalf("DetectElements failed with both halves off: %v", err)
	}

	if len(elements) != 0 {
		t.Errorf("got %d elements with both halves off, want none", len(elements))
	}
}

func TestVisionAdapter_EmptyRegionLinux(t *testing.T) {
	adapter := vision.NewAdapter(nil)

	elements, err := adapter.DetectElements(
		context.Background(),
		image.Rectangle{},
		config.DefaultConfig().Hints.Vision,
		false,
	)
	if err == nil {
		t.Fatalf("DetectElements accepted an empty region and returned %d elements", len(elements))
	}

	if elements != nil {
		t.Error("DetectElements returned elements alongside its error")
	}
}

func TestVisionAdapter_DetectCancelable(t *testing.T) {
	adapter := vision.NewAdapter(nil)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	elements, err := adapter.DetectElements(
		ctx,
		image.Rect(0, 0, 100, 100),
		config.DefaultConfig().Hints.Vision,
		false,
	)
	if err == nil {
		t.Fatal("DetectElements ignored a canceled context")
	}

	if elements != nil {
		t.Error("DetectElements returned elements for a canceled context")
	}
}

func TestVisionAdapter_HealthMissingLinux(t *testing.T) {
	// Words a user would search for. Which one this run hits depends on the
	// session, because DetectLinuxBackend caches the backend per process.
	nameable := []string{"display", "screencopy", "traineddata", "tesseract", "CGO"}

	adapter := vision.NewAdapter(nil)

	err := adapter.Health(context.Background())
	if err == nil {
		// Capturable session with language data installed.
		return
	}

	if !derrors.IsNotSupported(err) {
		t.Fatalf("Health failed with code %q, want CodeNotSupported so callers degrade: %v",
			derrors.GetCode(err), err)
	}

	for _, piece := range nameable {
		if strings.Contains(err.Error(), piece) {
			return
		}
	}

	t.Errorf("Health refuses without naming any of %v: %v", nameable, err)
}

func TestVisionAdapter_HealthRepeatable(t *testing.T) {
	adapter := vision.NewAdapter(nil)
	ctx := context.Background()

	first := derrors.GetCode(adapter.Health(ctx))

	for i := range 2 {
		if got := derrors.GetCode(adapter.Health(ctx)); got != first {
			t.Fatalf("Health call %d reported %q, want %q", i+2, got, first)
		}
	}
}

func TestVisionAdapter_CaptureLinux(t *testing.T) {
	adapter := vision.NewAdapter(nil)

	img, err := adapter.CaptureScreen(context.Background())

	switch {
	case err == nil && img == nil:
		t.Fatal(
			"CaptureScreen returned no image and no error; a caller cannot tell that apart from success",
		)
	case err == nil:
		if img.Rect.Dx() <= 0 || img.Rect.Dy() <= 0 {
			t.Errorf("CaptureScreen succeeded with an empty %v image", img.Rect)
		}
	case img != nil:
		t.Error("CaptureScreen returned an image alongside its error")
	}

	if err != nil && strings.Contains(err.Error(), "macOS") {
		t.Errorf("CaptureScreen still refuses as a macOS-only capability: %v", err)
	}
}

func TestVisionAdapter_CaptureCancelable(t *testing.T) {
	adapter := vision.NewAdapter(nil)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	img, err := adapter.CaptureScreen(ctx)
	if err == nil {
		t.Fatal("CaptureScreen ignored a canceled context")
	}

	if img != nil {
		t.Error("CaptureScreen returned an image for a canceled context")
	}
}

// TestVisionAdapter_NilLoggerLinux calls CaptureScreen because capture logs.
func TestVisionAdapter_NilLoggerLinux(t *testing.T) {
	adapter := vision.NewAdapter(nil)
	if adapter == nil {
		t.Fatal("NewAdapter(nil) returned nil")
	}

	_, _ = adapter.CaptureScreen(context.Background())
}

func TestVisionAdapter_PixelDetectorsLinux(t *testing.T) {
	adapter := vision.NewAdapter(nil)
	detectors := map[string]func(context.Context, image.Rectangle) ([]*element.Element, error){
		"DetectContours": func(ctx context.Context, region image.Rectangle) ([]*element.Element, error) {
			return adapter.DetectContours(ctx, region, config.DefaultConfig().Hints.Contour)
		},
		"DetectSegments": func(ctx context.Context, region image.Rectangle) ([]*element.Element, error) {
			return adapter.DetectSegments(ctx, region, config.DefaultConfig().Hints.Segment)
		},
	}

	for name, detect := range detectors {
		t.Run(name, func(t *testing.T) {
			elements, err := detect(context.Background(), image.Rect(0, 0, 100, 100))
			if err != nil && elements != nil {
				t.Errorf("returned %d elements alongside its error %v", len(elements), err)
			}

			elements, err = detect(context.Background(), image.Rectangle{})
			if err == nil || elements != nil {
				t.Errorf(
					"empty region = %d elements, %v; want an error and nothing else",
					len(elements),
					err,
				)
			}

			ctx, cancel := context.WithCancel(context.Background())
			cancel()

			elements, err = detect(ctx, image.Rect(0, 0, 100, 100))
			if derrors.GetCode(err) != derrors.CodeContextCanceled || elements != nil {
				t.Errorf(
					"canceled = %d elements, %v; want CodeContextCanceled and nothing else",
					len(elements),
					err,
				)
			}
		})
	}
}

func TestVisionAdapter_OwnWindowsLinux(t *testing.T) {
	adapter := vision.NewAdapter(nil)

	platformlinux.SetOwnWindowsHider(nil)

	if adapter.CaptureExcludesOwnWindows() {
		t.Error("CaptureExcludesOwnWindows() = true with no overlay to take off the screen")
	}

	platformlinux.SetOwnWindowsHider(func(_ image.Rectangle, capture func() error) error {
		return capture()
	})
	t.Cleanup(func() { platformlinux.SetOwnWindowsHider(nil) })

	if !adapter.CaptureExcludesOwnWindows() {
		t.Error("CaptureExcludesOwnWindows() = false with an overlay that takes itself off")
	}
}

func TestVisionAdapter_ReadTextLinux(t *testing.T) {
	text, err := vision.NewAdapter(nil).ReadText(context.Background(), image.Rect(0, 0, 100, 100))
	if !derrors.IsNotSupported(err) || text != "" {
		t.Fatalf("ReadText = %q, %v, want no text and CodeNotSupported", text, err)
	}
}

// TestVisionAdapter_ReadLines sends the empty
// region vim mode uses as a probe before it captures.
func TestVisionAdapter_ReadLines(t *testing.T) {
	lines, err := vision.NewAdapter(nil).ReadLines(
		context.Background(), image.Rectangle{}, ports.TextFast,
	)
	if lines != nil || err == nil {
		t.Fatalf("ReadLines(empty) = %v, %v, want nothing and an error", lines, err)
	}

	readable := platformlinux.LinesReadable()
	if readable != nil && !derrors.IsNotSupported(err) {
		t.Fatalf(
			"ReadLines(empty) = %v where lines cannot be read (%v), want CodeNotSupported",
			err,
			readable,
		)
	}

	if readable == nil && derrors.GetCode(err) != derrors.CodeInvalidInput {
		t.Fatalf("ReadLines(empty) = %v where lines can be read, want CodeInvalidInput", err)
	}
}

func TestVisionAdapter_OnceChangedLinux(t *testing.T) {
	adapter := vision.NewAdapter(nil)

	lines, err := adapter.ReadLinesOnceChanged(context.Background(), image.Rectangle{})
	_, fastErr := adapter.ReadLines(context.Background(), image.Rectangle{}, ports.TextFast)

	if lines != nil || derrors.GetCode(err) != derrors.GetCode(fastErr) {
		t.Fatalf("ReadLinesOnceChanged(empty) = %v, %v, want no lines and %v", lines, err, fastErr)
	}
}
