//go:build integration && linux

package linux

import (
	"image"
	"strings"
	"testing"
	"time"

	"github.com/y3owk1n/neru/internal/derrors"
)

// The only tests that run tesseract. Everything else in the OCR backend is
// tested in Go without an engine.
//
// They need no display server, the pixels are drawn here. They need the
// language data, which docs/guide/linux.md lists as required.
//
// Run with: go test -tags=integration ./internal/adapter/platform/linux/

// requireEngine skips when there's no language data, naming what's missing like
// the adapter does.
func requireEngine(t *testing.T) {
	t.Helper()

	err := OCRHealth()
	if err == nil {
		return
	}

	// The build needs tesseract's headers, which ship with the library, so a
	// failed load here is a loader bug, not a missing install.
	if err.Error() == ocrError(ocrStatusLibrary).Error() {
		t.Fatalf("libtesseract did not load: %v", err)
	}

	if derrors.IsNotSupported(err) {
		t.Skipf("no usable OCR engine: %v", err)
	}

	t.Fatalf("OCRHealth failed for a reason other than a missing engine: %v", err)
}

func TestRecognizeText_Rendered(t *testing.T) {
	requireEngine(t)

	const word = "HELLO"

	img := renderBlockText(word, image.Pt(60, 40), 8)

	words, _, err := RecognizeText(img, OCRParams{WordLevel: true, TimeoutMS: 5000})
	if err != nil {
		t.Fatalf("RecognizeText: %v", err)
	}

	if len(words) == 0 {
		t.Fatal("RecognizeText found no words in an image that is nothing but a word")
	}

	var found bool

	for _, got := range words {
		if !nearlyEqual(strings.ToUpper(strings.TrimSpace(got.Text)), word) {
			continue
		}

		found = true

		if !got.Bounds.In(img.Rect) {
			t.Errorf("word box %v is outside the %v image", got.Bounds, img.Rect)
		}

		if got.Bounds.Dx() < scaledWidth(word, 8)/2 {
			t.Errorf("word box %v is far narrower than the text drawn into the frame", got.Bounds)
		}

		if got.Confidence <= 0 || got.Confidence > 1 {
			t.Errorf("confidence %v is outside 0..1", got.Confidence)
		}
	}

	if !found {
		// Logging this text is fine. It's a literal drawn by this test.
		for _, got := range words {
			t.Logf("recognized %q at %v (confidence %.2f)", got.Text, got.Bounds, got.Confidence)
		}

		t.Errorf("recognized %d runs, none of them close to %q", len(words), word)
	}
}

// nearlyEqual accepts one substituted character. The crude 5x7 font has
// lookalike glyphs (tesseract reads its O as U), and confusions vary by engine
// and language pack. One substitution still means recognition worked.
func nearlyEqual(got, want string) bool {
	if len(got) != len(want) {
		return false
	}

	differences := 0

	for i := range want {
		if got[i] != want[i] {
			differences++
		}
	}

	return differences <= 1
}

func TestRecognizeText_BlankFrame(t *testing.T) {
	requireEngine(t)

	img := renderBlockText("", image.Pt(400, 200), 8)

	words, _, err := RecognizeText(img, OCRParams{TimeoutMS: 5000})
	if err != nil {
		t.Fatalf("RecognizeText on a blank frame: %v", err)
	}

	if len(words) != 0 {
		t.Errorf("found %d runs of text in a blank frame", len(words))
	}
}

func TestRecognizeText_DegenerateImage(t *testing.T) {
	requireEngine(t)

	words, _, err := RecognizeText(image.NewRGBA(image.Rectangle{}), OCRParams{})
	if err == nil {
		t.Fatalf("RecognizeText accepted an empty image and returned %d words", len(words))
	}
}

func TestRecognizeText_RepeatedUse(t *testing.T) {
	requireEngine(t)

	frames := []image.Point{{X: 60, Y: 40}, {X: 120, Y: 80}, {X: 20, Y: 10}, {X: 300, Y: 200}}

	for round := range 2 {
		for frame, origin := range frames {
			healthErr := OCRHealth()
			if healthErr != nil {
				t.Fatalf("round %d frame %d: OCRHealth: %v", round, frame, healthErr)
			}

			img := renderBlockText("HELLO", origin, 8)

			words, _, err := RecognizeText(img, OCRParams{WordLevel: true, TimeoutMS: 5000})
			if err != nil {
				t.Fatalf("round %d frame %d (%v): %v", round, frame, img.Rect, err)
			}

			if len(words) == 0 {
				t.Fatalf("round %d frame %d (%v) found nothing", round, frame, img.Rect)
			}
		}
	}
}

// TestRecognizeText_NoSlowdown has a loose bound on purpose.
// Clearing the adaptive classifier between frames once took this frame from
// 0.5s to 3.5s.
func TestRecognizeText_NoSlowdown(t *testing.T) {
	requireEngine(t)

	// Window sized and full of text, like a real activation when focused window
	// bounds can't be resolved.
	img := renderDenseText(1904, 994)

	var first time.Duration

	for round := range 3 {
		started := time.Now()

		words, stats, err := RecognizeText(img, OCRParams{TimeoutMS: 60000})
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}

		if len(words) == 0 {
			t.Fatalf("round %d found no text in a frame full of it", round)
		}

		elapsed := time.Since(started)
		t.Logf(
			"round %d: %d runs in %s (engine reported %s)",
			round,
			len(words),
			elapsed,
			stats.Recognition,
		)

		if round == 0 {
			first = elapsed

			continue
		}

		if elapsed > 4*first {
			t.Errorf("round %d took %s against %s for the first frame; "+
				"the engine is accumulating something across recognitions",
				round, elapsed, first)
		}
	}
}

// renderDenseText fills a frame with text like a real screen. Engine state
// grows per recognized word, so a sparse frame tests nothing.
func renderDenseText(width, height int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for i := range img.Pix {
		img.Pix[i] = 0xFF
	}

	const scale = 3

	cellWidth := scaledWidth("HELLO", scale) + blockGlyphWidth*scale
	cellHeight := blockGlyphHeight * scale * 3

	for y := cellHeight; y+cellHeight < height; y += cellHeight {
		for x := cellWidth; x+cellWidth < width; x += cellWidth {
			drawBlockText(img, "HELLO", image.Pt(x, y), scale)
		}
	}

	return img
}

// scaledWidth is how wide renderBlockText draws text, ignoring the margin.
func scaledWidth(text string, scale int) int {
	return len(text) * (blockGlyphWidth + blockGlyphSpacing) * scale
}

// blockGlyphs is a 5x7 bitmap font for exactly the letters these tests draw, so
// they need no rasterizer dependency.
const (
	blockGlyphWidth   = 5
	blockGlyphHeight  = 7
	blockGlyphSpacing = 1
)

// Each glyph is blockGlyphHeight newline separated rows, so it reads as the
// letter.
var blockGlyphs = map[rune]string{
	'H': "#...#\n#...#\n#...#\n#####\n#...#\n#...#\n#...#",
	'E': "#####\n#....\n#....\n####.\n#....\n#....\n#####",
	'L': "#....\n#....\n#....\n#....\n#....\n#....\n#####",
	'O': ".###.\n#...#\n#...#\n#...#\n#...#\n#...#\n.###.",
}

// renderBlockText draws text black on white at scale, inset by origin, on a
// canvas with margin. Empty text gives a blank frame.
func renderBlockText(text string, origin image.Point, scale int) *image.RGBA {
	width := origin.X*2 + max(1, len(text))*(blockGlyphWidth+blockGlyphSpacing)*scale
	height := origin.Y*2 + blockGlyphHeight*scale

	img := image.NewRGBA(image.Rect(0, 0, width, height))

	for i := range img.Pix {
		img.Pix[i] = 0xFF
	}

	drawBlockText(img, text, origin, scale)

	return img
}

// drawBlockText draws text onto img at origin, so callers can place several
// runs.
func drawBlockText(img *image.RGBA, text string, origin image.Point, scale int) {
	for index, letter := range text {
		glyph, ok := blockGlyphs[letter]
		if !ok {
			continue
		}

		left := origin.X + index*(blockGlyphWidth+blockGlyphSpacing)*scale

		for row, bits := range strings.Split(glyph, "\n") {
			for col, bit := range bits {
				if bit != '#' {
					continue
				}

				fillBlack(img,
					image.Rect(
						left+col*scale,
						origin.Y+row*scale,
						left+(col+1)*scale,
						origin.Y+(row+1)*scale,
					))
			}
		}
	}
}

func fillBlack(img *image.RGBA, rect image.Rectangle) {
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			offset := img.PixOffset(x, y)
			img.Pix[offset] = 0x00
			img.Pix[offset+1] = 0x00
			img.Pix[offset+2] = 0x00
			img.Pix[offset+3] = 0xFF
		}
	}
}
