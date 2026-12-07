//go:build integration && darwin

package vision

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"
)

func TestServeTextLines_RequestedImage(t *testing.T) {
	frame := loadFixtureFrame(
		t,
		filepath.Join("..", "platform", "testdata", "scripts", "cjk-16pt-2x.png"),
	)
	shows := image.Rect(1000, 500, 1000+frame.Rect.Dx()/2, 500+frame.Rect.Dy()/2)

	request, err := encodeLinesRequest(frame, shows, readLinesTestTimeoutMS, "")
	if err != nil {
		t.Fatalf("encode the request: %v", err)
	}

	var out bytes.Buffer

	err = ServeTextLines(context.Background(), request, &out)
	if err != nil {
		t.Fatalf("serve the request: %v", err)
	}

	var pieces []linePiece

	err = json.Unmarshal(out.Bytes(), &pieces)
	if err != nil {
		t.Fatalf("the answer is not JSON pieces: %v", err)
	}

	lines := groupLines(pieces)
	if len(lines) != len(cjkInk) {
		t.Fatalf("read %d lines, want %d", len(lines), len(cjkInk))
	}

	var first strings.Builder
	for _, piece := range lines[0] {
		first.WriteString(piece.Text)

		if !piece.Bounds.In(shows) {
			t.Fatalf(
				"%q is at %v, outside the rect the request shows, %v",
				piece.Text,
				piece.Bounds,
				shows,
			)
		}
	}

	//nolint:gosmopolitan
	if want := "今天的天气很好，我们去公园散步。"; first.String() != want {
		t.Fatalf("first line read as %q, want %q", first.String(), want)
	}
}

func TestServeTextLines_OtherBuild(t *testing.T) {
	frame := image.NewRGBA(image.Rect(0, 0, 4, 4))

	request, err := encodeLinesRequest(frame, image.Rect(0, 0, 2, 2), readLinesTestTimeoutMS, "")
	if err != nil {
		t.Fatalf("encode the request: %v", err)
	}

	raw := request.Bytes()
	copy(raw[len(linesMagic):], "some-other-build")

	err = ServeTextLines(context.Background(), bytes.NewReader(raw), &bytes.Buffer{})
	if err == nil {
		t.Fatal("a request from another build was served")
	}
}

// TestServeTextLines_WideWordInLatin expects the Korean and Russian
// lines to keep detection's read, because the Chinese model garbles them.
func TestServeTextLines_WideWordInLatin(t *testing.T) {
	frame := loadFixtureFrame(
		t,
		filepath.Join("..", "platform", "testdata", "scripts", "mixed-line-16pt-2x.png"),
	)

	request, err := encodeLinesRequest(
		frame,
		image.Rect(0, 0, frame.Rect.Dx()/2, frame.Rect.Dy()/2),
		readLinesTestTimeoutMS,
		"zh-Hans",
	)
	if err != nil {
		t.Fatalf("encode the request: %v", err)
	}

	var out bytes.Buffer

	err = ServeTextLines(context.Background(), request, &out)
	if err != nil {
		t.Fatalf("serve the request: %v", err)
	}

	var pieces []linePiece

	err = json.Unmarshal(out.Bytes(), &pieces)
	if err != nil {
		t.Fatalf("the answer is not JSON pieces: %v", err)
	}

	lines := groupLines(pieces)
	read := make([]string, 0, len(lines))

	for _, line := range lines {
		var text strings.Builder
		for _, piece := range line {
			text.WriteString(piece.Text)
		}

		read = append(read, text.String())
	}

	//nolint:gosmopolitan
	for _, want := range []string{"你好", "한국어", "Русский"} {
		if !slices.ContainsFunc(
			read,
			func(line string) bool { return strings.Contains(line, want) },
		) {
			t.Errorf("no line read has %q: %q", want, read)
		}
	}
}

// TestReadTextSample_EveryScript reads the warm-up sample. Arabic and
// Devanagari models compile on first read, so the sample needs real glyphs for
// both. macOS 26 reads no Hindi.
func TestReadTextSample_EveryScript(t *testing.T) {
	img, err := textSample()
	if err != nil {
		t.Fatalf("draw the sample: %v", err)
	}

	request, err := encodeLinesRequest(img, img.Rect, prepareTimeout.Milliseconds(), "")
	if err != nil {
		t.Fatalf("encode the request: %v", err)
	}

	var out bytes.Buffer

	err = ServeTextLines(context.Background(), request, &out)
	if err != nil {
		t.Fatalf("serve the request: %v", err)
	}

	var pieces []linePiece

	err = json.Unmarshal(out.Bytes(), &pieces)
	if err != nil {
		t.Fatalf("the answer is not JSON pieces: %v", err)
	}

	for _, script := range []struct {
		name     string
		language string
		table    *unicode.RangeTable
	}{
		{"Latin", "en-US", unicode.Latin},
		{"Arabic", "ar-SA", unicode.Arabic},
		{"Devanagari", "hi-IN", unicode.Devanagari},
		{"Han", "zh-Hans", unicode.Han},
	} {
		if !accurateReadReads(script.language) {
			t.Logf("this macOS reads no %s, so the test leaves it out", script.name)

			continue
		}

		found := slices.ContainsFunc(pieces, func(piece linePiece) bool {
			return strings.ContainsFunc(
				piece.Text,
				func(r rune) bool { return unicode.Is(script.table, r) },
			)
		})
		if !found {
			t.Errorf("the sample read no %s text", script.name)
		}
	}
}
