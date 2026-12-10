//go:build linux && cgo

package linux

import (
	"image"
	"testing"
)

// Painted on the mode's surface, the badges blinked off on each clear.
func TestLinuxOverlayManager_ClearBadges(t *testing.T) {
	t.Parallel()

	surface := &recordingSurface{scale: 1}
	overlay := &x11Overlay{}
	overlay.srf = &changeTrackedSurface{overlaySurface: surface}
	overlayManager := &Manager{backend: linuxOverlayBackendX11, x11: overlay}

	style := overlayBadgeStyle{fontSize: 12, paddingX: 4, paddingY: 2, borderWidth: 1}

	overlayManager.renderMu.Lock()
	overlayManager.modeIndicatorBadgeVisible = overlayManager.drawBadgeLocked(
		modeIndicatorBadgeSlot, 100, 100, "Bisect", overlayColors{}, style,
	)
	overlayManager.drawBadgeLocked(
		modeIndicatorBadgeSlot,
		140,
		120,
		"Bisect",
		overlayColors{},
		style,
	)
	overlayManager.renderMu.Unlock()

	if len(surface.clearedRects) != 0 || len(surface.rects) != 0 {
		t.Fatalf("moving the badge touched the mode surface: cleared %v, painted %d rectangles",
			surface.clearedRects, len(surface.rects))
	}

	overlayManager.Clear()

	if _, up := surface.badges[modeIndicatorBadgeSlot]; !up {
		t.Fatal("clearing the mode surface took the mode indicator badge down")
	}

	if !overlayManager.modeIndicatorBadgeVisible {
		t.Fatal("clearing the mode surface forgot the badge a capture has to take off")
	}
}

// Indicator corners and outline follow macOS and Windows: auto rounds to at
// most 6 px, 0 is square, and border_width 0 draws no outline.
func TestSharedOverlay_IndicatorBadgeLook(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		radius      int
		borderWidth float64
		scale       float64
		wantRadius  float64
		wantStroke  float64
	}{
		{
			name:        "auto radius caps at 6",
			radius:      -1,
			borderWidth: 1,
			scale:       1,
			wantRadius:  6,
			wantStroke:  1,
		},
		{
			name:        "zero radius keeps square corners",
			radius:      0,
			borderWidth: 1,
			scale:       1,
			wantRadius:  0,
			wantStroke:  1,
		},
		{
			name:        "configured radius",
			radius:      3,
			borderWidth: 1,
			scale:       1,
			wantRadius:  3,
			wantStroke:  1,
		},
		{
			name:        "zero border draws no outline",
			radius:      -1,
			borderWidth: 0,
			scale:       1,
			wantRadius:  6,
			wantStroke:  0,
		},
		{
			name:        "HiDPI scales radius and outline",
			radius:      3,
			borderWidth: 2,
			scale:       2,
			wantRadius:  6,
			wantStroke:  4,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			surface := &recordingSurface{scale: testCase.scale}
			overlay := &sharedOverlay{srf: surface}

			// Padding keeps the badge taller than 12 px, so the cap decides auto.
			overlay.DrawBadge(
				modeIndicatorBadgeSlot,
				100,
				100,
				"Hints",
				overlayColors{},
				overlayBadgeStyle{
					fontSize:     12,
					paddingX:     8,
					paddingY:     10,
					borderWidth:  testCase.borderWidth,
					borderRadius: testCase.radius,
				},
			)

			look, drawn := surface.badges[modeIndicatorBadgeSlot]
			if !drawn {
				t.Fatal("badge not drawn")
			}

			if look.radius != testCase.wantRadius || look.strokeWidth != testCase.wantStroke {
				t.Errorf("radius %v stroke %v, want radius %v stroke %v",
					look.radius, look.strokeWidth, testCase.wantRadius, testCase.wantStroke)
			}
		})
	}
}

// An indicator centers on the cursor plus its offset and stays on the active
// screen, as on macOS.
func TestSharedOverlay_IndicatorBadgePlacement(t *testing.T) {
	t.Parallel()

	style := overlayBadgeStyle{fontSize: 12, offsetX: 10, offsetY: 5, borderWidth: 1}

	tests := []struct {
		name       string
		scale      float64
		screen     image.Rectangle
		cursor     image.Point
		wantCenter image.Point
		wantRight  int
	}{
		{
			name:       "centered on the offset point",
			scale:      1,
			cursor:     image.Pt(100, 100),
			wantCenter: image.Pt(110, 105),
		},
		{
			name:       "offset in points on HiDPI",
			scale:      2,
			cursor:     image.Pt(100, 100),
			wantCenter: image.Pt(120, 110),
		},
		{
			name:       "placed from another screen",
			scale:      1,
			screen:     image.Rect(0, 0, 200, 200),
			cursor:     image.Pt(300, 100),
			wantCenter: image.Pt(310, 105),
		},
		{
			name:      "offset past the edge, kept border plus 2 points inside",
			scale:     1,
			screen:    image.Rect(0, 0, 200, 200),
			cursor:    image.Pt(195, 100),
			wantRight: 197,
		},
		{
			name:      "edge margin in points on HiDPI",
			scale:     2,
			screen:    image.Rect(0, 0, 400, 400),
			cursor:    image.Pt(395, 200),
			wantRight: 394,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			surface := &recordingSurface{scale: testCase.scale}
			overlay := &sharedOverlay{srf: surface}
			overlay.setActiveScreen(testCase.screen)

			overlay.DrawBadge(
				modeIndicatorBadgeSlot, testCase.cursor.X, testCase.cursor.Y,
				"Hints", overlayColors{}, style,
			)

			look := surface.badges[modeIndicatorBadgeSlot]
			corner := surface.badgeCorners[modeIndicatorBadgeSlot].Add(image.Pt(look.pad, look.pad))
			badgeRect := image.Rectangle{
				Min: corner,
				Max: corner.Add(image.Pt(look.width, look.height)),
			}

			if testCase.wantRight != 0 {
				if badgeRect.Max.X != testCase.wantRight {
					t.Errorf("badge ends at %d, want %d", badgeRect.Max.X, testCase.wantRight)
				}

				return
			}

			if center := badgeRect.Min.Add(badgeRect.Size().Div(2)); center != testCase.wantCenter {
				t.Errorf("badge %v centered at %v, want %v", badgeRect, center, testCase.wantCenter)
			}
		})
	}
}
