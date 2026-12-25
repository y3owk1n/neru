package ports

import (
	"sync"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// TextMetrics is the size of one line of text at one font, in the units of the
// font size. Width is the string's advance. Height is the font's line height
// (ascent plus descent), the same for any string at that font.
type TextMetrics struct {
	Width  float64
	Height float64
}

// TextMeasurer measures text with the text layer the overlays draw with, so a
// label can be fitted to its box before drawing.
//
// Text scales about linearly with font size. Measure once at the configured
// size when a style is built and scale for smaller sizes. A draw path must not
// call Measure for a new string.
//
// Implementations are concurrency-safe and never hop to a UI thread, since
// styles are built on the main thread before its run loop starts and on
// background goroutines later.
type TextMeasurer interface {
	// Measure returns the metrics of text drawn in family at size. family is a
	// resolved family (ports.ResolveFont). It reports derrors.CodeNotSupported
	// when the platform cannot measure, and callers degrade to an estimate.
	Measure(text, family string, size float64, bold bool) (TextMetrics, error)
}

var (
	textMeasurerMu sync.RWMutex
	textMeasurer   TextMeasurer = unsupportedTextMeasurer{}
)

// SetTextMeasurer installs the process-wide TextMeasurer. Call once during
// startup. Nil restores the unsupported default.
func SetTextMeasurer(measurer TextMeasurer) {
	textMeasurerMu.Lock()
	defer textMeasurerMu.Unlock()

	if measurer == nil {
		textMeasurer = unsupportedTextMeasurer{}

		return
	}

	textMeasurer = measurer
}

// MeasureText measures with the active TextMeasurer. Reports
// derrors.CodeNotSupported when none is installed (in tests, say).
func MeasureText(text, family string, size float64, bold bool) (TextMetrics, error) {
	textMeasurerMu.RLock()

	m := textMeasurer

	textMeasurerMu.RUnlock()

	return m.Measure(text, family, size, bold)
}

// unsupportedTextMeasurer is the default. It errors so a zero size is never
// taken for a measurement.
type unsupportedTextMeasurer struct{}

// Measure reports derrors.CodeNotSupported.
func (unsupportedTextMeasurer) Measure(string, string, float64, bool) (TextMetrics, error) {
	return TextMetrics{}, derrors.New(
		derrors.CodeNotSupported,
		"text measurement is not available on this platform",
	)
}
