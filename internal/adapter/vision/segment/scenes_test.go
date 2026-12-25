package segment_test

import (
	"context"
	"encoding/json"
	"image"
	"image/draw"
	"image/png"
	"os"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/vision/segment"
	"github.com/y3owk1n/neru/v2/internal/domain"
)

// TestDetect_RenderedScenes uses WebKit renderings drawn at
// 2x and scaled to 1x like a screen capture, with each clickable DOM element
// labeled.
func TestDetect_RenderedScenes(t *testing.T) {
	t.Parallel()

	// Ceilings are each scene's recorded hint count plus 25 percent. Plain
	// words get hints too (the article has only eight links).
	scenes := map[string]int{
		"article": 42,
		"table":   68,
		"chat":    78,
	}

	for name, maxHints := range scenes {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			img, targets := loadScene(t, name)

			rects, err := segment.Detect(context.Background(), img, 1, domain.SegmentTargetsWords)
			if err != nil {
				t.Fatalf("Detect() error = %v", err)
			}

			for _, target := range targets {
				hit := false

				for _, r := range rects {
					if (image.Point{(r.Min.X + r.Max.X) / 2, (r.Min.Y + r.Max.Y) / 2}).In(target) {
						hit = true

						break
					}
				}

				if !hit {
					t.Errorf("no hint lands on target %v", target)
				}
			}

			if len(rects) > maxHints {
				t.Errorf("%d hints, want at most %d", len(rects), maxHints)
			}
		})
	}
}

func loadScene(t *testing.T, name string) (*image.RGBA, []image.Rectangle) {
	t.Helper()

	file, err := os.Open("testdata/" + name + ".png")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()

	src, err := png.Decode(file)
	if err != nil {
		t.Fatal(err)
	}

	img := image.NewRGBA(src.Bounds())
	draw.Draw(img, img.Bounds(), src, image.Point{}, draw.Src)

	data, err := os.ReadFile("testdata/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}

	var boxes [][4]int

	err = json.Unmarshal(data, &boxes)
	if err != nil {
		t.Fatal(err)
	}

	targets := make([]image.Rectangle, 0, len(boxes))
	for _, b := range boxes {
		targets = append(targets, image.Rect(b[0], b[1], b[0]+b[2], b[1]+b[3]))
	}

	return img, targets
}
