//go:build windows

package windows

import (
	"context"
	"image"
	"unsafe"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// Screen capture through GDI: BitBlt from the desktop DC into a top-down
// 32-bit DIB section. The desktop DC spans the virtual screen. The process is
// per-monitor-v2 DPI aware (manifest from `just generate-winres`), so captured
// pixels match GetCursorPos and EnumDisplayMonitors coordinates.
const (
	srcCopy    = 0x00CC0020
	captureBlt = 0x40000000
	biRGB      = 0

	// captureDIBBitCount is the DIB depth, 32-bit BGRA in memory.
	captureDIBBitCount = 32
)

var (
	procGetDC     = user32.NewProc("GetDC")
	procReleaseDC = user32.NewProc("ReleaseDC")
	procBitBlt    = gdi32.NewProc("BitBlt")
)

// bitmapInfoHeader is BITMAPINFOHEADER. A 32-bit BI_RGB section has no color
// table, so CreateDIBSection can take it as the BITMAPINFO.
type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

// CaptureScreenRegion returns the pixels inside region as an RGBA image.
// region uses shared coordinates. The zero rectangle means the monitor under
// the cursor. The image is the size of region, with bounds from (0, 0). A
// region past the virtual screen fails since a clipped frame can't be placed.
// Spanning monitors is fine. From Windows 10 2004 Neru's own windows are left
// out (capture_exclusion.go). ctx is checked once on entry, BitBlt can't be
// canceled.
//
// Privacy: the image is the only copy that survives. Callers must never log
// it, derive log text from it, write it to disk, or keep it past the detection.
func CaptureScreenRegion(ctx context.Context, region image.Rectangle) (*image.RGBA, error) {
	err := ctx.Err()
	if err != nil {
		return nil, derrors.Wrap(err, derrors.CodeContextCanceled, "screen capture canceled")
	}

	resolved, err := resolveCaptureRegion(region)
	if err != nil {
		return nil, err
	}

	return withOwnWindowsExcluded(ctx, func() (*image.RGBA, error) {
		return bitBltRegion(resolved)
	})
}

// resolveCaptureRegion turns the request into the rectangle for BitBlt. Only
// the zero rectangle means the active screen. A degenerate region is refused,
// never widened to the full screen. So is one past the virtual screen.
func resolveCaptureRegion(region image.Rectangle) (image.Rectangle, error) {
	if region == (image.Rectangle{}) {
		bounds, err := activeScreenBounds()
		if err != nil {
			return image.Rectangle{}, derrors.Wrap(
				err,
				derrors.CodeActionFailed,
				"could not resolve the active screen to capture",
			)
		}

		bounds = bounds.Canon()
		if bounds.Empty() {
			return image.Rectangle{}, derrors.New(
				derrors.CodeActionFailed,
				"the active screen reports empty bounds, so there is nothing to capture",
			)
		}

		return bounds, nil
	}

	canonical := region.Canon()
	if canonical.Empty() {
		return image.Rectangle{}, derrors.Newf(
			derrors.CodeActionFailed,
			"the requested capture region %v is empty, and it will not be widened to the whole screen",
			region,
		)
	}

	desktop, err := virtualScreenBounds()
	if err != nil {
		return image.Rectangle{}, err
	}

	if !canonical.In(desktop) {
		return image.Rectangle{}, derrors.Newf(
			derrors.CodeActionFailed,
			"the requested capture region %v lies outside the screen %v",
			canonical,
			desktop,
		)
	}

	return canonical, nil
}

// virtualScreenBounds is the rectangle holding every monitor, from the same
// enumeration Screens uses.
func virtualScreenBounds() (image.Rectangle, error) {
	monitors, err := enumerateMonitors()
	if err != nil {
		return image.Rectangle{}, derrors.Wrap(
			err,
			derrors.CodeActionFailed,
			"could not enumerate monitors to validate the capture region",
		)
	}

	desktop := monitors[0].bounds
	for _, monitor := range monitors[1:] {
		desktop = desktop.Union(monitor.bounds)
	}

	return desktop, nil
}

// bitBltRegion reads region off the desktop DC into a new image.RGBA. The DIB
// is top-down BGRA, so only red and blue swap. Alpha is forced opaque, since
// image.RGBA is premultiplied and anything else would render darker.
func bitBltRegion(region image.Rectangle) (*image.RGBA, error) {
	width, height := region.Dx(), region.Dy()

	hdcScreen, _, _ := procGetDC.Call(0)
	if hdcScreen == 0 {
		return nil, derrors.New(
			derrors.CodeActionFailed,
			"could not open the desktop for reading. Is there an interactive desktop session?",
		)
	}
	defer func() { discardCall(procReleaseDC.Call(0, hdcScreen)) }()

	hdcMem, _, _ := procCreateCompatibleDC.Call(hdcScreen)
	if hdcMem == 0 {
		return nil, derrors.New(
			derrors.CodeInternal,
			"could not create a memory device context for the screen capture",
		)
	}
	defer func() { discardCall(procDeleteDC.Call(hdcMem)) }()

	header := bitmapInfoHeader{
		Width:       int32(width),
		Height:      -int32(height),
		Planes:      1,
		BitCount:    captureDIBBitCount,
		Compression: biRGB,
	}
	header.Size = uint32(unsafe.Sizeof(header))

	var bits unsafe.Pointer

	hDib, _, _ := procCreateDIBSection.Call(
		hdcScreen,
		uintptr(unsafe.Pointer(&header)),
		0, // DIB_RGB_COLORS
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	if hDib == 0 || bits == nil {
		return nil, derrors.New(
			derrors.CodeInternal,
			"could not allocate a buffer for the screen capture",
		)
	}
	defer func() { discardCall(procDeleteObject.Call(hDib)) }()

	prevObj, _, _ := procSelectObject.Call(hdcMem, hDib)
	if prevObj == 0 {
		return nil, derrors.New(
			derrors.CodeInternal,
			"could not select the capture buffer into its device context",
		)
	}
	defer func() { discardCall(procSelectObject.Call(hdcMem, prevObj)) }()

	ret, _, err := procBitBlt.Call(
		hdcMem,
		0,
		0,
		uintptr(width),
		uintptr(height),
		hdcScreen,
		uintptr(region.Min.X),
		uintptr(region.Min.Y),
		srcCopy|captureBlt,
	)

	callErr := win32Bool(ret, err)
	if callErr != nil {
		return nil, derrors.Wrap(
			callErr,
			derrors.CodeActionFailed,
			"BitBlt failed to capture the screen",
		)
	}

	// The DIB is tightly packed BGRA. 32-bit rows need no GDI padding.
	src := unsafe.Slice((*byte)(bits), width*height*bytesPerPixel)
	defer clear(src)

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for offset := 0; offset < len(src); offset += bytesPerPixel {
		img.Pix[offset] = src[offset+2]
		img.Pix[offset+1] = src[offset+1]
		img.Pix[offset+2] = src[offset]
		img.Pix[offset+3] = 0xFF
	}

	return img, nil
}
