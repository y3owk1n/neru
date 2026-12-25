//go:build linux && !cgo

package linux

import (
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// NewTextMeasurer returns a ports.TextMeasurer that refuses, since there's no
// cairo without CGO. Callers fall back to their estimate.
func NewTextMeasurer() ports.TextMeasurer {
	return unsupportedTextMeasurer{}
}

// unsupportedTextMeasurer reports derrors.CodeNotSupported for every string.
type unsupportedTextMeasurer struct{}

// Measure implements ports.TextMeasurer.
func (unsupportedTextMeasurer) Measure(string, string, float64, bool) (ports.TextMetrics, error) {
	return ports.TextMetrics{}, derrors.New(
		derrors.CodeNotSupported,
		"text measurement requires CGO-enabled Linux builds",
	)
}
