package ports

import (
	"context"
	"image"

	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/domain/element"
)

// VisionPort detects UI elements from screen captures through text
// recognition and rectangle detection.
//
// Used only for the frontmost window when hints.strategy is "vision". The menu
// bar, Dock and notification center always use the AX tree.
type VisionPort interface {
	// Health returns nil if the component is healthy.
	Health(ctx context.Context) error

	// DetectElements captures screenBounds and returns the interactive
	// elements found in it, with roles from a heuristic classifier.
	DetectElements(
		ctx context.Context,
		screenBounds image.Rectangle,
		cfg config.HintsVisionConfig,
		splitWord bool,
	) ([]*element.Element, error)

	// DetectContours captures screenBounds and returns what the contour
	// detector (ported from wl-kbptr) finds, as untitled vision-only buttons.
	DetectContours(
		ctx context.Context,
		screenBounds image.Rectangle,
		cfg config.HintsContourConfig,
	) ([]*element.Element, error)

	// DetectSegments captures screenBounds and returns what the segment
	// detector finds (controls, pictures, words), as untitled vision-only
	// buttons. cfg says what to hint.
	DetectSegments(
		ctx context.Context,
		screenBounds image.Rectangle,
		cfg config.HintsSegmentConfig,
	) ([]*element.Element, error)

	// DetectSegmentsAsRead is DetectSegments on the frame the last fast read
	// of region captured, so the overlay doesn't blink on Linux, where a
	// capture hides it. Captures afresh when there is no such frame or the
	// detector can't use it.
	DetectSegmentsAsRead(
		ctx context.Context,
		region image.Rectangle,
		cfg config.HintsSegmentConfig,
	) ([]*element.Element, error)

	// CaptureScreen returns the current screen image, with bounds starting at
	// (0, 0). macOS captures the primary display. Linux captures the screen
	// under the cursor, since Wayland has no primary display.
	//
	// The image is screen content. Never log it, derive log text from it,
	// write it to disk, or keep it past the detection that asked for it.
	CaptureScreen(ctx context.Context) (*image.RGBA, error)

	// ReadText reads the text in rect (global coordinates) alone, a second
	// look at one hint for copy_text. Returns CodeNotSupported where
	// DetectElements already reads text accurately. Never log the text.
	ReadText(ctx context.Context, rect image.Rectangle) (string, error)

	// PrepareAccurateRead warms up TextAccurate on first call and returns a
	// channel closed when done. Never blocks. On macOS Vision compiles its
	// models on first use after an install or OS update (up to a minute), so
	// the adapter reads a sample of every script. Wait on the channel before
	// an accurate read or the models compile twice. Already closed where
	// nothing compiles.
	PrepareAccurateRead() <-chan struct{}

	// ReadLines reads region (global coordinates) top to bottom, one slice of
	// words with bounds per line. Never log the text. CodeNotSupported where
	// unavailable. An empty region probes support: CodeNotSupported or
	// CodeInvalidInput.
	ReadLines(ctx context.Context, region image.Rectangle, level TextLevel) ([][]TextPiece, error)

	// ReadLinesOnceChanged waits until region differs from the last fast read
	// and has settled (a scroll may still be animating), then reads it at
	// TextFast. If nothing changes in time it returns the last read's lines.
	ReadLinesOnceChanged(ctx context.Context, region image.Rectangle) ([][]TextPiece, error)

	// AccurateReadDiffers reports whether TextAccurate reads anything TextFast
	// doesn't. When false, a caller can keep its fast read.
	AccurateReadDiffers() bool

	// CaptureExcludesOwnWindows reports whether captures leave out Neru's
	// windows. When false, a hints refresh hides the old labels first so they
	// aren't read back as targets.
	CaptureExcludesOwnWindows() bool

	// ForgetLastRead frees the frame ReadLinesOnceChanged compares against.
	// A full screen frame is tens of megabytes.
	ForgetLastRead()
}

// TextLevel is how carefully ReadLines reads.
type TextLevel int

const (
	// TextFast reads quickly and misreads small text.
	TextFast TextLevel = iota
	// TextAccurate reads slowly and gets small text right.
	TextAccurate
)

// TextPiece is one word read off the screen, with its global bounds. Word is
// its index in the line.
type TextPiece struct {
	Text   string
	Bounds image.Rectangle
	Word   int
	// Background is the color behind the word as 0xRRGGBB, or zero if unknown.
	Background uint32
	// BorderAbove and BorderBelow are the distances from the word's box to the
	// nearest border above and below, or zero if none within a few lines. A
	// border is a non-text line spanning the row, like a card edge, an input
	// outline or a section rule.
	BorderAbove, BorderBelow int
}
