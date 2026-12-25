//go:build linux && cgo

package linux

import (
	"image"
	"slices"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
	hintscomponent "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/hints"
	recursivegridcomponent "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/recursivegrid"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
)

// recordedRect is one rectangle a shared draw passed to its backend. rounded
// tells the two primitives apart (rectPrim has no radius).
type recordedRect struct {
	bounds    image.Rectangle
	radius    float64
	fill      uint32
	border    uint32
	lineWidth float64
	rounded   bool
}

// recordingSurface is an overlaySurface that records draws and paints nothing,
// so these tests need no display.
//
// Hint badges aren't recorded in rects. The radius tests count shapes, and the
// badge beside each label would only add noise.
type recordingSurface struct {
	scale        float64
	rects        []recordedRect
	texts        []recordedText
	clearedRects []image.Rectangle
	clears       int
	flushes      int
	badges       map[int]badgeLook
	badgeCorners map[int]image.Point

	// frameOps is the order of frame lifecycle calls. beginFrame picks the writable
	// Wayland buffer, so a clear before it wipes the buffer on screen and leaves the
	// next one stale. No counter can see that.
	frameOps []string
}

// recordedText is one painted string with everything that decides its look.
// Most tests read only the string. Glyph position, size and color tests need the
// rest.
type recordedText struct {
	text         string
	matched      string
	fontFamily   string
	center       image.Point
	fontSize     float64
	color        uint32
	matchedColor uint32
	bold         bool
}

func (s *recordingSurface) alive() bool { return true }

func (s *recordingSurface) surfaceScale() float64 { return s.scale }

func (s *recordingSurface) ensureBuffers() {}

func (s *recordingSurface) beginFrame() bool {
	s.frameOps = append(s.frameOps, "beginFrame")

	return true
}

func (s *recordingSurface) surfaceClear() {
	s.frameOps = append(s.frameOps, "surfaceClear")
	s.clears++
}

func (s *recordingSurface) clearFrame() { s.clears++ }

func (s *recordingSurface) surfaceClearRect(rect image.Rectangle) {
	s.clearedRects = append(s.clearedRects, rect)
}

func (s *recordingSurface) surfaceFlush() {
	s.frameOps = append(s.frameOps, "surfaceFlush")
	s.flushes++
}

func (s *recordingSurface) surfaceHide() {}

func (s *recordingSurface) showIndicator() {}

func (s *recordingSurface) finishIndicator() {}

func (s *recordingSurface) syncBeforeAnimation() {}

func (s *recordingSurface) rectPrim(bounds image.Rectangle, fill, border uint32, _ float64) {
	s.rects = append(s.rects, recordedRect{bounds: bounds, fill: fill, border: border})
}

func (s *recordingSurface) roundedRectPrim(
	bounds image.Rectangle, radius float64, fill, border uint32, lineWidth float64,
) {
	s.rects = append(s.rects, recordedRect{
		bounds: bounds, radius: radius, fill: fill, border: border,
		lineWidth: lineWidth, rounded: true,
	})
}

func (s *recordingSurface) mouseActionPrim(badge.MouseActionFrame) {}

func (s *recordingSurface) hintBadgePrim(
	image.Rectangle, float64, int, badge.HintArrow, uint32, uint32, float64,
) {
}

func (s *recordingSurface) textPrim(
	text, matched, fontFamily string,
	centerX, centerY, fontSize float64, color, matchedColor uint32, bold bool,
) {
	s.texts = append(s.texts, recordedText{
		text:         text,
		matched:      matched,
		fontFamily:   fontFamily,
		center:       image.Pt(int(centerX), int(centerY)),
		fontSize:     fontSize,
		color:        color,
		matchedColor: matchedColor,
		bold:         bold,
	})
}

// badgePrim keeps each slot's last look, so a test can tell a separate badge
// surface from one painted on the overlay.
func (s *recordingSurface) badgePrim(slot int, corner image.Point, look badgeLook) badgeOutcome {
	if s.badges == nil {
		s.badges = map[int]badgeLook{}
		s.badgeCorners = map[int]image.Point{}
	}

	s.badges[slot] = look
	s.badgeCorners[slot] = corner

	return badgeShown
}

func (s *recordingSurface) hideBadgePrim(slot int) { delete(s.badges, slot) }

// paintedText reports whether the surface was asked to paint a string.
func (s *recordingSurface) paintedText(text string) bool {
	_, found := s.findText(text)

	return found
}

// findText returns the last paint of a string, with how it was painted.
func (s *recordingSurface) findText(text string) (recordedText, bool) {
	for _, painted := range slices.Backward(s.texts) {
		if painted.text == text {
			return painted, true
		}
	}

	return recordedText{}, false
}

// paintedStrings returns just the painted strings, for failure messages. Use
// findText to check how a glyph looks.
func (s *recordingSurface) paintedStrings() []string {
	painted := make([]string, len(s.texts))
	for index, recorded := range s.texts {
		painted[index] = recorded.text
	}

	return painted
}

// forget drops everything recorded so far, so a test can check what one call
// painted.
func (s *recordingSurface) forget() {
	s.rects = nil
	s.texts = nil
	s.clearedRects = nil
	s.frameOps = nil
	s.clears = 0
	s.flushes = 0
}

// The expected radii match macOS (overlay_darwin.m, auto = 4 points clamped to
// half the shorter side) and Windows (badge.BoundaryAutoRadiusCap).
func TestSharedOverlay_HintsBoundaryRadius(t *testing.T) {
	t.Parallel()

	// A 100x40 element has a half shorter side of 20, so auto caps at 4 and an
	// oversized radius clamps to 20.
	const (
		elementWidth  = 100
		elementHeight = 40
	)

	center := image.Pt(200, 200)
	wantBounds := image.Rect(150, 180, 250, 220)

	tests := []struct {
		name       string
		configured int
		scale      float64
		wantRadius float64
	}{
		{name: "auto resolves to the boundary cap", configured: -1, scale: 1, wantRadius: 4},
		{name: "zero keeps sharp corners", configured: 0, scale: 1, wantRadius: 0},
		{name: "a configured radius is drawn", configured: 8, scale: 1, wantRadius: 8},
		{
			name: "an oversized radius clamps to the shape", configured: 999, scale: 1,
			wantRadius: 20,
		},
		{name: "auto cap in points on HiDPI", configured: -1, scale: 2, wantRadius: 8},
		{name: "a configured radius in points on HiDPI", configured: 8, scale: 2, wantRadius: 16},
		{
			name: "HiDPI clamps to the shape in device pixels", configured: 999, scale: 2,
			wantRadius: 20,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cfg := config.DefaultConfig()
			cfg.Hints.BoundaryHighlight.Enabled = true
			cfg.Hints.BoundaryHighlight.BorderRadius = testCase.configured

			surface := &recordingSurface{scale: testCase.scale}
			overlay := &sharedOverlay{srf: surface}

			overlay.drawHints(
				[]*hintscomponent.Hint{
					hintscomponent.NewHint(
						"a", center, image.Pt(elementWidth, elementHeight), "",
					),
				},
				hintscomponent.BuildStyle(cfg.Hints, nil),
				badge.HintOnTarget,
			)

			if len(surface.rects) != 1 {
				t.Fatalf("drew %d rectangles, want 1 (the boundary highlight)", len(surface.rects))
			}

			boundary := surface.rects[0]
			if boundary.bounds != wantBounds {
				t.Errorf("boundary bounds = %v, want %v", boundary.bounds, wantBounds)
			}

			if !boundary.rounded {
				t.Fatal("boundary was drawn with the sharp-cornered primitive, " +
					"so its configured radius reaches nothing")
			}

			if boundary.radius != testCase.wantRadius {
				t.Errorf("boundary radius = %v, want %v", boundary.radius, testCase.wantRadius)
			}
		})
	}
}

// Auto is a full pill here and on Windows. macOS resolves -1 to
// MIN(height/2, 6) in drawGridLabel:.
func TestSharedOverlay_FrameLabelRadius(t *testing.T) {
	t.Parallel()

	// Font 20 with explicit padding gives a 20x28 plate, widened to a 28 px
	// square as macOS draws it. Auto caps the radius at 6, and half a side, 14,
	// is the clamp ceiling.
	const (
		labelFontSize = 20
		paddingX      = 3
		paddingY      = 2
	)

	cell := image.Rect(0, 0, 200, 200)
	wantBounds := image.Rect(86, 86, 114, 114)

	tests := []struct {
		name       string
		configured int
		wantRadius float64
	}{
		{name: "auto caps at 6 as on macOS", configured: -1, wantRadius: 6},
		{name: "zero keeps sharp corners", configured: 0, wantRadius: 0},
		{name: "a configured radius is drawn", configured: 4, wantRadius: 4},
		{name: "an oversized radius clamps to the plate", configured: 999, wantRadius: 14},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			style := recursivegridcomponent.NewStyle(recursivegridcomponent.StyleOptions{
				FontSize:                    labelFontSize,
				LabelBackground:             true,
				LabelBackgroundPaddingX:     paddingX,
				LabelBackgroundPaddingY:     paddingY,
				LabelBackgroundBorderRadius: testCase.configured,
			})

			surface := &recordingSurface{scale: 1}
			overlay := &sharedOverlay{srf: surface}

			overlay.drawFrame(
				[]image.Rectangle{cell},
				[]rune{'A'},
				nil,
				domain.GridDimensions{},
				style,
				style.FitDraw(1, []image.Rectangle{cell}, domain.GridDimensions{}),
				recursivegridcomponent.VirtualPointerState{},
			)

			// The cell first, then the label plate on top.
			if len(surface.rects) != 2 {
				t.Fatalf("drew %d rectangles, want 2 (the cell and its label plate)",
					len(surface.rects))
			}

			plate := surface.rects[1]
			if plate.bounds != wantBounds {
				t.Errorf("label plate bounds = %v, want %v", plate.bounds, wantBounds)
			}

			if !plate.rounded {
				t.Fatal("the label plate was drawn with the sharp-cornered primitive, " +
					"so its configured radius reaches nothing")
			}

			if plate.radius != testCase.wantRadius {
				t.Errorf("label plate radius = %v, want %v", plate.radius, testCase.wantRadius)
			}
		})
	}
}
