//go:build linux && !cgo

package linux

import (
	"image"

	"github.com/y3owk1n/neru/internal/derrors"
)

// OCRHealth always returns derrors.CodeNotSupported. Tesseract needs cgo.
func OCRHealth() error {
	return derrors.New(
		derrors.CodeNotSupported,
		"the vision hint strategy requires CGO-enabled Linux builds: text "+
			"recognition is linked against tesseract",
	)
}

// RecognizeText always returns derrors.CodeNotSupported, so an empty result
// is never mistaken for a screen with no text.
func RecognizeText(img *image.RGBA, params OCRParams) ([]OCRWord, OCRStats, error) {
	_, _ = img, params

	return nil, OCRStats{}, derrors.New(
		derrors.CodeNotSupported,
		"text recognition requires CGO-enabled Linux builds",
	)
}

// RecognizeLines always returns derrors.CodeNotSupported.
func RecognizeLines(img *image.RGBA, params OCRParams) ([]OCRSymbol, OCRStats, error) {
	_, _ = img, params

	return nil, OCRStats{}, derrors.New(
		derrors.CodeNotSupported,
		"text recognition requires CGO-enabled Linux builds",
	)
}

// LinesReadable always returns derrors.CodeNotSupported.
func LinesReadable() error {
	return derrors.New(
		derrors.CodeNotSupported,
		"text recognition requires CGO-enabled Linux builds",
	)
}
