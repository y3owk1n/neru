//go:build integration && windows

package windows

import (
	"context"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/y3owk1n/neru/internal/derrors"
)

// These run Windows.Media.Ocr. The end-to-end test needs an interactive
// desktop and an OCR language pack (stock images install one for the display
// language).
//
// Run with: go test -tags=integration ./internal/adapter/platform/windows/

// requireEngine skips when there's no OCR language pack, naming it as the
// adapter does.
func requireEngine(t *testing.T) {
	t.Helper()

	err := OCRHealth(t.Context())
	if err == nil {
		return
	}

	if derrors.IsNotSupported(err) {
		t.Skipf("no usable OCR engine: %v", err)
	}

	t.Fatalf("OCRHealth failed for a reason other than a missing engine: %v", err)
}

func TestRecognizeText_ScreenWord(t *testing.T) {
	requireEngine(t)

	screen, err := activeScreenBounds()
	if err != nil {
		t.Skipf("no active screen: %v", err)
	}

	const word = "HELLO"

	// A white card with the word in black, with margin around it.
	card := image.Rect(screen.Min.X+40, screen.Min.Y+40, screen.Min.X+440, screen.Min.Y+200)
	textBox := card.Inset(40)

	overlay := paintedOverlay(t, card, 0xFFFFFFFF)
	overlay.DrawTextCentered(word, textBox, "", 48, 0xFF000000, true)

	flushErr := overlay.Flush()
	if flushErr != nil {
		t.Fatalf("Flush: %v", flushErr)
	}

	img, words, stats := readCard(t, card, word)

	t.Logf("recognized %d runs in %s", len(words), stats.Recognition)

	// Where the word should be, in frame coordinates.
	expected := textBox.Sub(card.Min)

	for _, got := range words {
		if !strings.EqualFold(got.Text, word) {
			continue
		}

		if !got.Bounds.In(img.Rect) {
			t.Errorf("word box %v is outside the %v frame", got.Bounds, img.Rect)
		}

		if !got.Bounds.Overlaps(expected) {
			t.Errorf("word box %v does not overlap the %v it was drawn in", got.Bounds, expected)
		}

		if got.Bounds.Dx() < expected.Dx()/4 {
			t.Errorf("word box %v is far narrower than the text drawn into the frame", got.Bounds)
		}

		if got.Confidence <= 0 || got.Confidence > 1 {
			t.Errorf("confidence %v is outside 0..1", got.Confidence)
		}

		return
	}

	// The frame is live screen content, so log boxes only, never text.
	for _, got := range words {
		t.Logf("recognized a run of %d characters at %v", len(got.Text), got.Bounds)
	}

	t.Errorf("recognized %d runs, none of them %q", len(words), word)
}

// readCard captures and reads card until word is found or a few seconds pass
// (the overlay appears some time after Flush). It returns the last frame and
// the words read.
func readCard(
	t *testing.T,
	card image.Rectangle,
	word string,
) (*image.RGBA, []OCRWord, OCRStats) {
	t.Helper()

	deadline := time.Now().Add(3 * time.Second)

	for {
		time.Sleep(100 * time.Millisecond)

		// Raw copy, since CaptureScreenRegion leaves out Neru's windows.
		img, err := bitBltRegion(card)
		if err != nil {
			t.Fatalf("bitBltRegion(%v): %v", card, err)
		}

		words, stats, err := RecognizeText(
			context.Background(),
			img,
			OCRParams{WordLevel: true, TimeoutMS: 5000},
		)
		if err != nil {
			t.Fatalf("RecognizeText: %v", err)
		}

		found := slices.ContainsFunc(words, func(got OCRWord) bool {
			return strings.EqualFold(got.Text, word)
		})
		if found || time.Now().After(deadline) {
			return img, words, stats
		}
	}
}

// TestRecognizeText_BlankFrame needs no desktop.
func TestRecognizeText_BlankFrame(t *testing.T) {
	requireEngine(t)

	img := image.NewRGBA(image.Rect(0, 0, 400, 200))
	for i := range img.Pix {
		img.Pix[i] = 0xFF
	}

	words, _, err := RecognizeText(context.Background(), img, OCRParams{TimeoutMS: 5000})
	if err != nil {
		t.Fatalf("RecognizeText on a blank frame: %v", err)
	}

	if len(words) != 0 {
		t.Errorf("found %d runs of text in a blank frame", len(words))
	}
}

func TestRecognizeText_OverWideFrame(t *testing.T) {
	requireEngine(t)

	img := image.NewRGBA(image.Rect(0, 0, 3840, 200))
	for i := range img.Pix {
		img.Pix[i] = 0xFF
	}

	words, _, err := RecognizeText(context.Background(), img, OCRParams{TimeoutMS: 10000})
	if err != nil {
		t.Fatalf("RecognizeText on a 3840-wide frame: %v", err)
	}

	for _, got := range words {
		if !got.Bounds.In(img.Rect) {
			t.Errorf("word box %v is outside the %v frame it was read from", got.Bounds, img.Rect)
		}
	}
}

func TestRecognizeText_DegenerateImage(t *testing.T) {
	words, _, err := RecognizeText(
		context.Background(),
		image.NewRGBA(image.Rectangle{}),
		OCRParams{},
	)
	if err == nil {
		t.Fatalf("RecognizeText accepted an empty image and returned %d words", len(words))
	}
}
