package badge

import (
	"image"
	"math"
)

const (
	// monitorSelectMinLabelSize and monitorSelectMinSubtitleSize are the
	// smallest the picker's two lines shrink to. Neither hides, since the label
	// is the key and the subtitle is the monitor's name.
	monitorSelectMinLabelSize    = 12
	monitorSelectMinSubtitleSize = 8
)

// MonitorSelectText is the text of one monitor select panel and what limits
// its size. Sizes, padding and the gap are in font units, as configured.
type MonitorSelectText struct {
	Label    string
	Subtitle string

	LabelFamily    string
	SubtitleFamily string

	// LabelSize and SubtitleSize are the configured sizes, and the ceilings.
	LabelSize    float64
	SubtitleSize float64

	// PadX and PadY are the panel padding on each side. Gap separates the
	// label from the subtitle.
	PadX float64
	PadY float64
	Gap  float64
}

// FitIn returns label and subtitle sizes that keep both inside the panel,
// which every backend caps at maxFraction of the monitor. monitor is in device
// pixels and scale is device pixels per font unit, so sizes come back in font
// units. Each line fits the panel width, then the label shrinks until both
// lines fit its height. Label is bold, subtitle regular, on every platform.
//
// It measures at draw time since the monitor name isn't known earlier.
// Results are cached per string and the picker draws once per activation.
func (t MonitorSelectText) FitIn(
	monitor image.Rectangle,
	scale, maxFraction float64,
) (float64, float64) {
	if scale <= 0 {
		scale = 1
	}

	availableW := float64(monitor.Dx())/scale*maxFraction - t.PadX*paddingSideCount
	availableH := float64(monitor.Dy())/scale*maxFraction - t.PadY*paddingSideCount

	labelSize := t.LabelSize
	subtitleSize := t.SubtitleSize

	labelMetrics := MeasureLabels([]string{t.Label}, t.LabelFamily, t.LabelSize, true)
	if labelMetrics.WidthPerSize > 0 {
		labelSize = min(labelSize, availableW*fitFill/labelMetrics.WidthPerSize)
	}

	var subtitleH float64

	if t.Subtitle != "" {
		subtitleMetrics := MeasureLabels(
			[]string{t.Subtitle}, t.SubtitleFamily, t.SubtitleSize, false,
		)
		if subtitleMetrics.WidthPerSize > 0 {
			subtitleSize = min(subtitleSize, availableW*fitFill/subtitleMetrics.WidthPerSize)
		}

		subtitleSize = wholeSizeAtLeast(
			subtitleSize,
			scale,
			monitorSelectMinSubtitleSize,
			t.SubtitleSize,
		)
		subtitleH = subtitleSize*subtitleMetrics.HeightPerSize + t.Gap
	}

	if labelMetrics.HeightPerSize > 0 {
		labelSize = min(labelSize, (availableH*fitFill-subtitleH)/labelMetrics.HeightPerSize)
	}

	labelSize = wholeSizeAtLeast(labelSize, scale, monitorSelectMinLabelSize, t.LabelSize)

	return labelSize, subtitleSize
}

// wholeSizeAtLeast rounds size down to a whole device pixel, like FontFit, and
// holds it at floor, which never exceeds configured.
func wholeSizeAtLeast(size, scale, floor, configured float64) float64 {
	size = math.Floor(size*scale) / scale

	return max(size, min(floor, configured))
}
