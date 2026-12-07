package icon

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"sync"
)

// Rec. 601 luma coefficients, so the desaturated glyph keeps its contrast
// against the tile.
const (
	lumaRed   = 0.299
	lumaGreen = 0.587
	lumaBlue  = 0.114

	// neutralGray is the mix target and pausedContrast the share of contrast
	// kept. Three fifths stays readable and distinct at 22 px. Alpha is left
	// alone because the Win32 tray gets straight alpha where GDI expects
	// premultiplied, and fading would expose that.
	neutralGray    = 128.0
	pausedContrast = 0.6
)

// BrandPaused returns the Brand tile desaturated and flattened for the paused
// state. It's derived from Brand so the two can't drift. macOS uses template
// glyphs (see trayicon_darwin.go). Computed once per process. If decoding
// fails it returns Brand, though TestBrandPaused makes that unreachable.
func BrandPaused() []byte {
	return brandPaused()
}

// brandPaused derives the paused tile once and remembers it.
var brandPaused = sync.OnceValue(func() []byte {
	flattened, err := flattenToPaused(Brand)
	if err != nil {
		return Brand
	}

	return flattened
})

// flattenToPaused decodes a PNG tile, desaturates and flattens it, and
// re-encodes it.
func flattenToPaused(tile []byte) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(tile))
	if err != nil {
		return nil, err
	}

	bounds := src.Bounds()
	dst := image.NewNRGBA(bounds)

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			dst.Set(x, y, pausedPixel(src.At(x, y)))
		}
	}

	var out bytes.Buffer

	err = png.Encode(&out, dst)
	if err != nil {
		return nil, err
	}

	return out.Bytes(), nil
}

// pausedPixel desaturates one pixel and flattens its contrast, leaving its
// alpha untouched.
func pausedPixel(c color.Color) color.NRGBA {
	nrgba := color.NRGBAModel.Convert(c).(color.NRGBA) //nolint:forcetypeassert // NRGBAModel converts to color.NRGBA by definition.

	luma := lumaRed*float64(nrgba.R) + lumaGreen*float64(nrgba.G) + lumaBlue*float64(nrgba.B)
	gray := uint8(luma*pausedContrast + neutralGray*(1-pausedContrast))

	return color.NRGBA{
		R: gray,
		G: gray,
		B: gray,
		A: nrgba.A,
	}
}
