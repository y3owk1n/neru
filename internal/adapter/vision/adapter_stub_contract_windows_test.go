//go:build windows

package vision_test

import (
	"context"
	"image"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	platformwindows "github.com/y3owk1n/neru/internal/adapter/platform/windows"
	"github.com/y3owk1n/neru/internal/adapter/vision"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/ports"
)

// The only CodeNotSupported recognition may return is a missing OCR language
// pack. On headless CI, capture may fail and the pack may be missing.

func TestVisionAdapter_RecognitionWindows(t *testing.T) {
	adapter := vision.NewAdapter(nil)
	ctx := context.Background()

	tests := []struct {
		name string
		call func() error
	}{
		{
			name: "Health",
			call: func() error { return adapter.Health(ctx) },
		},
		{
			name: "ReadLines",
			call: func() error {
				lines, err := adapter.ReadLines(ctx, image.Rect(0, 0, 100, 100), ports.TextFast)
				if err != nil && lines != nil {
					t.Errorf("ReadLines returned %d lines alongside its error", len(lines))
				}

				return err
			},
		},
		{
			name: "DetectElements",
			call: func() error {
				elements, err := adapter.DetectElements(
					ctx,
					image.Rect(0, 0, 100, 100),
					config.DefaultConfig().Hints.Vision,
					false,
				)
				if err != nil && elements != nil {
					t.Errorf(
						"DetectElements returned %d elements alongside its error",
						len(elements),
					)
				}

				return err
			},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			err := testCase.call()
			if err == nil {
				return
			}

			if derrors.IsNotSupported(err) && !strings.Contains(err.Error(), "language") {
				t.Errorf("%s reports CodeNotSupported without naming the OCR language "+
					"pack, which is the only thing Windows can be missing: %v",
					testCase.name, err)
			}
		})
	}
}

func TestVisionAdapter_CaptureWindows(t *testing.T) {
	adapter := vision.NewAdapter(nil)
	ctx := context.Background()

	img, err := adapter.CaptureScreen(ctx)
	if (img == nil) == (err == nil) {
		t.Fatalf(
			"CaptureScreen returned image=%v err=%v; want exactly one of the two",
			img != nil,
			err,
		)
	}

	if derrors.IsNotSupported(err) {
		t.Errorf(
			"CaptureScreen reports CodeNotSupported on Windows, which has a capture backend: %v",
			err,
		)
	}

	elements, err := adapter.DetectContours(
		ctx,
		image.Rect(0, 0, 100, 100),
		config.DefaultConfig().Hints.Contour,
	)
	if err != nil && elements != nil {
		t.Errorf("DetectContours returned %d elements alongside its error %v", len(elements), err)
	}

	if derrors.IsNotSupported(err) {
		t.Errorf(
			"DetectContours reports CodeNotSupported on Windows, which has a capture backend: %v",
			err,
		)
	}

	segments, err := adapter.DetectSegments(
		ctx,
		image.Rect(0, 0, 100, 100),
		config.DefaultConfig().Hints.Segment,
	)
	if err != nil && segments != nil {
		t.Errorf("DetectSegments returned %d elements alongside its error %v", len(segments), err)
	}

	if derrors.IsNotSupported(err) {
		t.Errorf(
			"DetectSegments reports CodeNotSupported on Windows, which has a capture backend: %v",
			err,
		)
	}
}

func TestVisionAdapter_EmptyRegionWindows(t *testing.T) {
	adapter := vision.NewAdapter(nil)
	ctx := context.Background()

	contours, err := adapter.DetectContours(
		ctx,
		image.Rectangle{},
		config.DefaultConfig().Hints.Contour,
	)
	if err == nil {
		t.Fatalf("DetectContours accepted an empty region and returned %d elements", len(contours))
	}

	if contours != nil {
		t.Error("DetectContours returned elements alongside its error")
	}

	segments, err := adapter.DetectSegments(
		ctx,
		image.Rectangle{},
		config.DefaultConfig().Hints.Segment,
	)
	if err == nil {
		t.Fatalf("DetectSegments accepted an empty region and returned %d elements", len(segments))
	}

	if segments != nil {
		t.Error("DetectSegments returned elements alongside its error")
	}

	elements, err := adapter.DetectElements(
		ctx,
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

func TestVisionAdapter_HalvesOffWindows(t *testing.T) {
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

// TestVisionAdapter_OwnWindows2004 uses
// build 19041, the first with WDA_EXCLUDEFROMCAPTURE.
func TestVisionAdapter_OwnWindows2004(t *testing.T) {
	want := windows.RtlGetVersion().BuildNumber >= 19041

	if got := vision.NewAdapter(nil).CaptureExcludesOwnWindows(); got != want {
		t.Errorf("CaptureExcludesOwnWindows() = %v on build %d, want %v",
			got, windows.RtlGetVersion().BuildNumber, want)
	}
}

func TestVisionAdapter_ReadTextWindows(t *testing.T) {
	text, err := vision.NewAdapter(nil).ReadText(context.Background(), image.Rect(0, 0, 100, 100))
	if !derrors.IsNotSupported(err) || text != "" {
		t.Fatalf("ReadText = %q, %v, want no text and CodeNotSupported", text, err)
	}
}

func TestVisionAdapter_OnceChangedWindows(t *testing.T) {
	adapter := vision.NewAdapter(nil)

	lines, err := adapter.ReadLinesOnceChanged(context.Background(), image.Rectangle{})
	_, fastErr := adapter.ReadLines(context.Background(), image.Rectangle{}, ports.TextFast)

	if lines != nil || derrors.GetCode(err) != derrors.GetCode(fastErr) {
		t.Fatalf("ReadLinesOnceChanged(empty) = %v, %v, want no lines and %v", lines, err, fastErr)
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

	engine := platformwindows.OCRHealth(t.Context())
	if engine != nil && derrors.GetCode(err) != derrors.GetCode(engine) {
		t.Fatalf(
			"ReadLines(empty) = %v with no OCR engine (%v), want the engine's answer",
			err,
			engine,
		)
	}

	if engine == nil && derrors.GetCode(err) != derrors.CodeInvalidInput {
		t.Fatalf("ReadLines(empty) = %v with an OCR engine, want CodeInvalidInput", err)
	}
}
