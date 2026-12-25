package badge

import (
	"image"
	"math"

	"github.com/y3owk1n/neru/v2/internal/ports"
)

// fitFill is the share of a box a fitted label may fill. The margin allows for
// hinting at small sizes and a renderer whose advances differ a little from
// the one that measured (DirectWrite against GDI on Windows).
const fitFill = 0.9

// LabelMetrics is the room a label takes per unit of font size. Text scales
// about linearly, so metrics measured at the configured size hold for smaller
// sizes too.
type LabelMetrics struct {
	WidthPerSize  float64
	HeightPerSize float64
}

// MeasureLabels returns the metrics of the widest of texts, measured with
// ports.MeasureText or estimated like EstimateTextWidth when that fails. One
// set of metrics lets every label in a draw share one size. It calls the
// platform, so call it when building a Style, never on a draw path.
func MeasureLabels(texts []string, family string, size float64, bold bool) LabelMetrics {
	if size <= 0 {
		size = fallbackFontSize
	}

	var widest LabelMetrics

	for _, text := range texts {
		metrics := measureLabel(text, family, size, bold)

		widest.WidthPerSize = max(widest.WidthPerSize, metrics.WidthPerSize)
		widest.HeightPerSize = max(widest.HeightPerSize, metrics.HeightPerSize)
	}

	return widest
}

// measureLabel measures one label, falling back to the estimate on any
// failure.
func measureLabel(text, family string, size float64, bold bool) LabelMetrics {
	if text == "" {
		return LabelMetrics{}
	}

	measured, err := ports.MeasureText(text, family, size, bold)
	if err != nil || measured.Width <= 0 || measured.Height <= 0 {
		return LabelMetrics{
			WidthPerSize:  float64(len([]rune(text))) * textWidthMultiplier,
			HeightPerSize: textHeightMultiplier,
		}
	}

	return LabelMetrics{
		WidthPerSize:  measured.Width / size,
		HeightPerSize: measured.Height / size,
	}
}

// Repeated returns the metrics of count copies of m side by side, for grid
// labels whose length is only known at draw time. Ignores kerning, which can
// only make the result slightly wider.
func (m LabelMetrics) Repeated(count int) LabelMetrics {
	return LabelMetrics{
		WidthPerSize:  m.WidthPerSize * float64(max(count, 1)),
		HeightPerSize: m.HeightPerSize,
	}
}

// FontFit sizes a label whose box is fixed by geometry. The configured size is
// a ceiling, the label shrinks to fit, and it hides only when the floor
// doesn't fit.
type FontFit struct {
	// Requested is the configured font size. A label is never scaled up.
	Requested float64
	// Floor is the smallest size worth drawing. Equal to Requested means never
	// shrink. Zero or less means one device pixel.
	Floor float64
	// Multiplier requires the box's short side to be at least Multiplier
	// times the font size. Zero or less disables the requirement.
	Multiplier float64
	// Metrics is the label's room per unit of font size. Zero fits on
	// Multiplier alone.
	Metrics LabelMetrics
	// PadX and PadY are the plate padding on each side, in Requested's units.
	PadX float64
	PadY float64
}

// SizeIn returns the font size to draw at inside box and whether to draw. box
// is in device pixels and scale is device pixels per font unit, so the result
// is in Requested's units. It rounds down to a whole device pixel, which every
// backend realizes and which keeps font caches small.
func (f FontFit) SizeIn(box image.Rectangle, scale float64) (float64, bool) {
	if f.Requested <= 0 || box.Empty() {
		return 0, false
	}

	if scale <= 0 {
		scale = 1
	}

	width := float64(box.Dx()) / scale
	height := float64(box.Dy()) / scale

	size := f.Requested

	if f.Multiplier > 0 {
		size = min(size, min(width, height)/f.Multiplier)
	}

	if f.Metrics.WidthPerSize > 0 {
		size = min(size, (width*fitFill-f.PadX*paddingSideCount)/f.Metrics.WidthPerSize)
	}

	if f.Metrics.HeightPerSize > 0 {
		size = min(size, (height*fitFill-f.PadY*paddingSideCount)/f.Metrics.HeightPerSize)
	}

	floor := min(f.Floor, f.Requested)
	if size < floor || size <= 0 {
		return 0, false
	}

	// Whole device pixels, but never below the floor the label just cleared.
	size = max(math.Floor(size*scale)/scale, floor)
	if size <= 0 {
		return 0, false
	}

	return size, true
}

// SizeAcross fits one size to several boxes, the smallest deciding.
// Transitions use it so a label fits both end frames and keeps one font size
// throughout.
func (f FontFit) SizeAcross(scale float64, boxes ...image.Rectangle) (float64, bool) {
	size, show := 0.0, false

	for _, box := range boxes {
		fitted, ok := f.SizeIn(box, scale)
		if !ok {
			return 0, false
		}

		if !show || fitted < size {
			size = fitted
		}

		show = true
	}

	return size, show
}
