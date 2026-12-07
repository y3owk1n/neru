//go:build integration && darwin

package vision

import (
	"math"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadImageLines_Canceled(t *testing.T) {
	frame := loadFixtureFrame(
		t,
		filepath.Join("..", "platform", "testdata", "scripts", "cjk-16pt-2x.png"),
	)

	if readLinesFromImageCanceled(frame, 2) {
		t.Fatal("a canceled read returned lines, want none")
	}

	if len(readLinesFromImage(frame, 2)) == 0 {
		t.Fatal("the read after a canceled one read nothing")
	}
}

// TestReadLines_WideCharInk uses Chinese and Japanese. Gaps inside a character
// like 测 and narrow punctuation like 」 made the old even split 2.4 points off
// on average.
func TestReadLines_WideCharInk(t *testing.T) {
	frame := loadFixtureFrame(
		t,
		filepath.Join("..", "platform", "testdata", "scripts", "cjk-16pt-2x.png"),
	)

	lines := map[int][]readPiece{}
	for _, piece := range readLinesFromImage(frame, 2) {
		if strings.TrimSpace(piece.text) != "" {
			lines[piece.line] = append(lines[piece.line], piece)
		}
	}

	if len(lines) != len(cjkInk) {
		t.Fatalf("read %d lines, want %d", len(lines), len(cjkInk))
	}

	offsets, count := 0.0, 0

	for index, want := range cjkInk {
		got := lines[index]
		if len(got) != len(want) {
			t.Errorf(
				"line %d read as %d pieces %v, want one per character of %v",
				index,
				len(got),
				got,
				want,
			)

			continue
		}

		for offset, piece := range got {
			ink := want[offset]
			if piece.text != ink.char {
				t.Errorf("line %d piece %d is %q, want %q", index, offset, piece.text, ink.char)

				continue
			}

			offsets += math.Abs(piece.x + piece.width/2 - ink.x)
			count++

			if ink.x < piece.x || ink.x > piece.x+piece.width {
				t.Errorf("line %d: %q spans %.1f to %.1f, which misses its ink at %.1f",
					index, piece.text, piece.x, piece.x+piece.width, ink.x)
			}
		}
	}

	if count > 0 && offsets/float64(count) > maxMeanInkOffset {
		t.Errorf("boxes are %.2f points from their ink on average, want at most %.2f",
			offsets/float64(count), maxMeanInkOffset)
	}
}
