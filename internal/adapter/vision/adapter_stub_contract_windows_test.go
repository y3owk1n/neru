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

// Windows implements both halves of ports.VisionPort, capture through BitBlt
// off the desktop DC and recognition through Windows.Media.Ocr, so this file
// pins the shape of each answer rather than a refusal. Every method returns a
// result or a live reason, never neither and never both. The one
// CodeNotSupported recognition may answer with is a missing OCR language
// pack, and that answer has to say so, because it is the failure a user can
// fix.
//
// The tests here run on a headless CI runner too. Capture accepts a live
// failure (no interactive desktop), recognition accepts a missing language
// pack, and both reject only the answers a caller could misread.

// TestVisionAdapter_RecognitionAnswersOnWindows is the half that protects the
// user. A nil from DetectElements or Health would select the vision strategy
// and then silently produce no hints, and an unexplained CodeNotSupported
// would send them to the wrong remedy.
func TestVisionAdapter_RecognitionAnswersOnWindows(t *testing.T) {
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

// TestVisionAdapter_CaptureAnswersOnWindows pins that capture and contour
// are implemented. They hand back a frame or a live failure, and never the
// CodeNotSupported the `other` slot answers with, which would tell the hint
// pipeline the contour strategy is unavailable on a platform that has it.
func TestVisionAdapter_CaptureAnswersOnWindows(t *testing.T) {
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

// TestVisionAdapter_DetectionRefusesAnEmptyRegion pins the one input that
// must not be widened. An empty rectangle would otherwise be read as "the
// whole screen" by the capture underneath, and a caller asking for a window
// must never receive the display.
func TestVisionAdapter_DetectionRefusesAnEmptyRegion(t *testing.T) {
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

// TestVisionAdapter_DetectionHonorsBothHalvesOff pins the one documented
// "neither" answer. With hints.vision.detect_text and detect_rectangles both
// off there is nothing to run, which is the user's own instruction rather than
// a failure, so it is an empty result and not an error.
func TestVisionAdapter_DetectionHonorsBothHalvesOff(t *testing.T) {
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

// TestVisionAdapter_CaptureExcludesOwnWindowsFromWindows10Version2004 pins
// that Windows leaves Neru's own windows out of a capture exactly from build
// 19041, the first to honor WDA_EXCLUDEFROMCAPTURE. A hints refresh that reads
// the screen takes the old labels off first only when this is false, so a
// true on an older build would let it read them back as targets.
func TestVisionAdapter_CaptureExcludesOwnWindowsFromWindows10Version2004(t *testing.T) {
	want := windows.RtlGetVersion().BuildNumber >= 19041

	if got := vision.NewAdapter(nil).CaptureExcludesOwnWindows(); got != want {
		t.Errorf("CaptureExcludesOwnWindows() = %v on build %d, want %v",
			got, windows.RtlGetVersion().BuildNumber, want)
	}
}

// TestVisionAdapter_ReadTextDefersToThePassOnWindows pins that there is no
// second, more careful read here. Windows.Media.Ocr already reads text
// accurately in the detection pass, so ReadText reports CodeNotSupported with
// no text, and copy_text keeps the text the pass read.
func TestVisionAdapter_ReadTextDefersToThePassOnWindows(t *testing.T) {
	text, err := vision.NewAdapter(nil).ReadText(context.Background(), image.Rect(0, 0, 100, 100))
	if !derrors.IsNotSupported(err) || text != "" {
		t.Fatalf("ReadText = %q, %v, want no text and CodeNotSupported", text, err)
	}
}

// TestVisionAdapter_ReadLinesOnceChangedAnswersAsReadLinesDoes pins that the
// read vim mode makes after a scroll answers a region with no area the way a
// fast ReadLines does, so a machine with no OCR language pack refuses it with
// the same reason.
func TestVisionAdapter_ReadLinesOnceChangedAnswersAsReadLinesDoes(t *testing.T) {
	adapter := vision.NewAdapter(nil)

	lines, err := adapter.ReadLinesOnceChanged(context.Background(), image.Rectangle{})
	_, fastErr := adapter.ReadLines(context.Background(), image.Rectangle{}, ports.TextFast)

	if lines != nil || derrors.GetCode(err) != derrors.GetCode(fastErr) {
		t.Fatalf("ReadLinesOnceChanged(empty) = %v, %v, want no lines and %v", lines, err, fastErr)
	}
}

// TestVisionAdapter_ReadLinesAnswersWhetherLinesCanBeRead pins the question
// vim mode asks before it captures anything. An empty region answers
// what the OCR engine answers where lines cannot be read, CodeNotSupported
// naming the language pack on a machine with none, and CodeInvalidInput where
// they can, never nothing at all.
func TestVisionAdapter_ReadLinesAnswersWhetherLinesCanBeRead(t *testing.T) {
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
