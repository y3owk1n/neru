//go:build linux && !cgo

package linux

import (
	"testing"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

func TestUnsupportedTextMeasurer_Measure(t *testing.T) {
	// A zero size with nil error would make every label fit every box.
	_, err := NewTextMeasurer().Measure("A", "DejaVu Sans", 10, false)
	if !derrors.IsNotSupported(err) {
		t.Fatalf("Measure() error = %v, want CodeNotSupported", err)
	}
}
