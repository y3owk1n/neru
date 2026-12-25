//go:build windows

package windows

import (
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/fontcache"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

var procGetTextExtentPoint32W = gdi32.NewProc("GetTextExtentPoint32W")

// gdiSize mirrors SIZE.
type gdiSize struct {
	cx int32
	cy int32
}

// NewTextMeasurer returns a GDI-backed ports.TextMeasurer that caches each
// string for the life of the process. It measures for both renderers.
// DirectWrite advances differ by a few percent at most, which is within the
// fit policy's margin.
func NewTextMeasurer() ports.TextMeasurer {
	return fontcache.NewMeasurer(measureText)
}

// measureText realizes the GDI renderer's font on a private memory DC, so
// it's safe on any goroutine and stays off the render thread.
func measureText(text, family string, size float64, bold bool) (ports.TextMetrics, error) {
	if size <= 0 {
		return ports.TextMetrics{}, derrors.New(
			derrors.CodeInvalidInput,
			"text cannot be measured at a font size that is not positive",
		)
	}

	// GDI realizes whole pixel sizes, like gdiTextRenderer.font. Scale back
	// so a fractional size isn't under-measured.
	pixelSize := max(int(size), 1)

	utf16Text, err := windows.UTF16FromString(text)
	if err != nil {
		return ports.TextMetrics{}, derrors.Wrap(
			err,
			derrors.CodeInvalidInput,
			"text is not valid UTF-16",
		)
	}

	hdc, _, _ := procCreateCompatibleDC.Call(0)
	if hdc == 0 {
		return ports.TextMetrics{}, derrors.New(derrors.CodeInternal, "CreateCompatibleDC failed")
	}

	defer func() { discardCall(procDeleteDC.Call(hdc)) }()

	hFont, err := createGDIFont(family, pixelSize, bold)
	if err != nil {
		return ports.TextMetrics{}, derrors.Wrap(
			err,
			derrors.CodeInternal,
			"GDI could not realize the font",
		)
	}

	defer func() { discardCall(procDeleteObject.Call(hFont)) }()

	previous, _, _ := procSelectObject.Call(hdc, hFont)
	defer func() { discardCall(procSelectObject.Call(hdc, previous)) }()

	var extent gdiSize

	// The length excludes the terminator UTF16FromString appends.
	measured, _, _ := procGetTextExtentPoint32W.Call(
		hdc,
		uintptr(unsafe.Pointer(&utf16Text[0])),
		uintptr(len(utf16Text)-1),
		uintptr(unsafe.Pointer(&extent)),
	)
	if measured == 0 {
		return ports.TextMetrics{}, derrors.New(
			derrors.CodeInternal,
			"GetTextExtentPoint32W failed",
		)
	}

	ratio := size / float64(pixelSize)

	return ports.TextMetrics{
		Width:  float64(extent.cx) * ratio,
		Height: float64(extent.cy) * ratio,
	}, nil
}
