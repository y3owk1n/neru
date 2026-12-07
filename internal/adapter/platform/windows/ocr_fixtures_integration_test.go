//go:build integration && windows

package windows

import (
	"context"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ocrFixturePhrases are lines in each frame in ../testdata/ocr, rendered in the
// macOS system font on 1080p or 4K white frames. The tilde path line is left
// out because engines read its punctuation differently.
var ocrFixturePhrases = []string{"denotes breaking CLI changes.", "Settings Downloads Help"}

// TestRecognizeText_SmallUIText matters for copy_text, which has no second
// read on Windows.
func TestRecognizeText_SmallUIText(t *testing.T) {
	requireEngine(t)

	paths, err := filepath.Glob(filepath.Join("..", "testdata", "ocr", "*.png"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no OCR fixtures found: %v", err)
	}

	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			words, _, err := RecognizeText(
				context.Background(),
				loadOCRFixture(t, path),
				OCRParams{TimeoutMS: 10000},
			)
			if err != nil {
				t.Fatalf("RecognizeText: %v", err)
			}

			texts := make([]string, 0, len(words))
			for _, word := range words {
				texts = append(texts, word.Text)
			}

			read := strings.Join(strings.Fields(strings.Join(texts, " ")), " ")

			for _, want := range ocrFixturePhrases {
				if !strings.Contains(read, want) {
					t.Errorf("read %q, want it to contain %q", read, want)
				}
			}
		})
	}
}

// loadOCRFixture decodes a fixture frame into the RGBA a capture produces.
func loadOCRFixture(t *testing.T, path string) *image.RGBA {
	t.Helper()

	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() { _ = file.Close() }()

	decoded, err := png.Decode(file)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}

	frame := image.NewRGBA(decoded.Bounds())
	draw.Draw(frame, frame.Rect, decoded, decoded.Bounds().Min, draw.Src)

	return frame
}
