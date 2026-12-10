package badge

import (
	"image"
	"math"
)

// Badge metrics macOS draws with, in points. Linux and Windows multiply them by
// their display scale. macOS keeps them in Objective-C (overlay_darwin.m), and
// TestBadgeMetricsMatchDarwin in internal/architecture holds the two together.
const (
	// HintPaddingXRatio and the three below size hint, indicator and grid
	// label badges (resolvedHintPaddingX/Y).
	HintPaddingXRatio = 0.4
	HintPaddingYRatio = 0.2
	HintPaddingXMin   = 4
	HintPaddingYMin   = 2

	// SearchPaddingXRatio and the three below size the hint search box
	// (searchInputPaddingXResolved/YResolved).
	SearchPaddingXRatio = 0.9
	SearchPaddingYRatio = 0.5
	SearchPaddingXMin   = 8
	SearchPaddingYMin   = 5

	// BadgeAutoRadiusCap, SearchAutoRadiusCap and BoundaryAutoRadiusCap cap
	// the auto corner radius, border_radius = -1.
	BadgeAutoRadiusCap    = 6
	SearchAutoRadiusCap   = 8
	BoundaryAutoRadiusCap = 4

	// PlateCellInset is how much smaller than its cell a grid label plate
	// stays (gridBadgeRectInCellRect:).
	PlateCellInset = 4

	// lineHeightMultiplier is about the line height macOS measures for its
	// system font.
	lineHeightMultiplier = 1.2
)

// HintPadding resolves the padding of a hint, indicator or grid label badge.
// A configured value is in points. A negative one is automatic, from fontSize,
// which is already scaled.
func HintPadding(fontSize float64, paddingX, paddingY int, scale float64) (int, int) {
	return resolvePadding(fontSize, paddingX, HintPaddingXRatio, HintPaddingXMin, scale),
		resolvePadding(fontSize, paddingY, HintPaddingYRatio, HintPaddingYMin, scale)
}

// SearchPadding is HintPadding for the hint search box.
func SearchPadding(fontSize float64, paddingX, paddingY int, scale float64) (int, int) {
	return resolvePadding(fontSize, paddingX, SearchPaddingXRatio, SearchPaddingXMin, scale),
		resolvePadding(fontSize, paddingY, SearchPaddingYRatio, SearchPaddingYMin, scale)
}

func resolvePadding(fontSize float64, configured int, ratio, floor, scale float64) int {
	if configured >= 0 {
		return Scaled(float64(configured), scale)
	}

	return max(Scaled(floor, scale), int(math.Round(fontSize*ratio)))
}

// Scaled converts points to pixels at scale.
func Scaled(points, scale float64) int {
	return int(math.Round(points * scale))
}

// LineHeight is the height of one line of text at fontSize.
func LineHeight(fontSize float64) int {
	return int(math.Ceil(fontSize * lineHeightMultiplier))
}

// HintSize returns the size of a hint, indicator or grid label badge for text
// in font, whose size is already scaled. Never narrower than tall, as macOS
// draws it (hintRectForHint:).
func HintSize(text string, font TextFont, paddingX, paddingY int, scale float64) (int, int) {
	if font.Size <= 0 {
		font.Size = fallbackFontSize
	}

	padX, padY := HintPadding(font.Size, paddingX, paddingY, scale)
	height := LineHeight(font.Size) + padY*paddingSideCount
	width := TextWidth(text, font.Family, font.Size, font.Bold) + padX*paddingSideCount

	return max(width, height), height
}

// PlateRect centers a width by height grid label plate in cell, clamped to
// the cell less PlateCellInset points as macOS does. Empty when the cell has
// no room, and the label draws without a plate.
func PlateRect(cell image.Rectangle, width, height int, scale float64) image.Rectangle {
	inset := Scaled(PlateCellInset, scale)

	maxWidth, maxHeight := cell.Dx()-inset, cell.Dy()-inset
	if maxWidth <= 0 || maxHeight <= 0 {
		return image.Rectangle{}
	}

	return CenteredIn(cell, min(width, maxWidth), min(height, maxHeight))
}

// ScaledRadius is BorderRadius for a configured radius and auto cap in points.
func ScaledRadius(configured int, bounds image.Rectangle, autoCap, scale float64) float64 {
	if configured > 0 {
		configured = Scaled(float64(configured), scale)
	}

	return BorderRadius(configured, bounds, autoCap*scale)
}
