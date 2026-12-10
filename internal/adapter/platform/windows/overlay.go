//go:build windows

package windows

import (
	"errors"
	"fmt"
	"image"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	overlayClassName = "neru-overlay"

	wsPopup                 = 0x80000000
	wsExLayered             = 0x00080000
	wsExTransparent         = 0x00000020
	wsExTopmost             = 0x00000008
	wsExToolWindow          = 0x00000080
	wsExNoActivate          = 0x08000000
	wsExNoRedirectionBitmap = 0x00200000
	// lwaAlpha is LWA_ALPHA, so SetLayeredWindowAttributes applies the alpha.
	lwaAlpha         = 0x2
	layeredOpaque    = 255
	swHide           = 0
	swShowNoActivate = 4
	hwndTopMost      = ^uintptr(0)
	swpNoActivate    = 0x0010
	swpShowWindow    = 0x0040
	swpNoMove        = 0x0002
	swpNoSize        = 0x0001

	wmNCHitTest   = 0x0084
	htTransparent = ^uintptr(0) // HTTRANSPARENT, LRESULT -1

	defaultOverlayFont = "Segoe UI"
	fwBold             = 700
	fwNormal           = 400
	dtCenter           = 0x00000001
	dtVCenter          = 0x00000004
	dtSingleLine       = 0x00000020
	transparentBk      = 1

	bmpV4Size     = 108
	biBitfields   = 3
	ulwAlpha      = 2
	bytesPerPixel = 4
	acSrcOver     = 0
	acSrcAlpha    = 1

	// DIB section bit depth for ARGB overlay rendering.
	dibBitCount = 32

	// Channel masks for BITMAPV4HEADER in BGRA pixel layout.
	maskRed   = 0x00FF0000
	maskGreen = 0x0000FF00
	maskBlue  = 0x000000FF
	maskAlpha = 0xFF000000

	// ARGB compositing constants.
	alphaMax = 255

	// GDI text rendering defaults.
	defaultFontSize = 14
	gdiWhiteText    = 0x00FFFFFF

	// LCS_WINDOWS_COLOR_SPACE, 'Win ' as a little endian FOURCC.
	colorSpaceWinRGB = 0x206E6957

	// pixelHalf is the offset from a pixel's corner to its center.
	pixelHalf = 0.5

	// Triangle coverage is sampled on a triangleSamples x triangleSamples grid
	// per pixel against the three half planes. Connector arrows are tiny, so
	// it's cheap.
	triangleVertices = 3
	triangleSamples  = 4
)

var (
	errInvalidOverlayBounds = errors.New("invalid overlay bounds")
	errOverlayNil           = errors.New("overlay is nil")
	errOverlayNotInit       = errors.New("overlay window is not initialized")
)

var (
	gdi32 = windows.NewLazySystemDLL("gdi32.dll")

	procCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC           = gdi32.NewProc("DeleteDC")
	procCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	procSelectObject       = gdi32.NewProc("SelectObject")
	procDeleteObject       = gdi32.NewProc("DeleteObject")
	procSetBkMode          = gdi32.NewProc("SetBkMode")
	procSetTextColor       = gdi32.NewProc("SetTextColor")
	procCreateFontW        = gdi32.NewProc("CreateFontW")

	procRegisterClassExW            = user32.NewProc("RegisterClassExW")
	procCreateWindowExW             = user32.NewProc("CreateWindowExW")
	procDestroyWindow               = user32.NewProc("DestroyWindow")
	procShowWindow                  = user32.NewProc("ShowWindow")
	procSetLayeredWindowAttributes  = user32.NewProc("SetLayeredWindowAttributes")
	procSetWindowPos                = user32.NewProc("SetWindowPos")
	procDefWindowProcW              = user32.NewProc("DefWindowProcW")
	procIsWindow                    = user32.NewProc("IsWindow")
	procUpdateLayeredWindowIndirect = user32.NewProc("UpdateLayeredWindowIndirect")
	procDrawTextW                   = user32.NewProc("DrawTextW")

	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")

	overlayClassOnce  sync.Once
	errOverlayClass   error
	overlayWndProcPtr uintptr

	// afterBoundsSnapshot is a test hook run right after createHWNDLocked's
	// bounds snapshot, so a test can land a ResizeTo in that gap.
	afterBoundsSnapshot func(*OverlayWindow)
)

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     windows.Handle
	hIcon         windows.Handle
	hCursor       windows.Handle
	hbrBackground windows.Handle
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       windows.Handle
}

// drawKind says which primitive a drawCmd is.
type drawKind uint8

const (
	drawFill drawKind = iota
	drawRoundedFill
	drawStroke
	drawRoundedStroke
	drawTriangle
	drawText
)

// drawCmd is one queued primitive. Commands paint in queue order, so later
// shapes land on top, as on every backend.
type drawCmd struct {
	kind     drawKind
	rect     image.Rectangle
	color    uint32
	radius   float64
	width    int
	vertices [triangleVertices]image.Point
	text     string
	font     string
	fontSize float64
	bold     bool
	// clip limits a text command's pixels, none when empty.
	clip image.Rectangle
}

// bounds is the rectangle a command can touch, before clipping to the surface.
func (c drawCmd) bounds() image.Rectangle {
	if c.kind != drawTriangle {
		// Text paints one pixel of antialiasing padding
		// (gdiTextRenderer.paint). Rectangles use the same inset.
		return c.rect.Inset(-1)
	}

	rect := image.Rectangle{Min: c.vertices[0], Max: c.vertices[0]}
	for _, vertex := range c.vertices {
		rect.Min.X = min(rect.Min.X, vertex.X)
		rect.Min.Y = min(rect.Min.Y, vertex.Y)
		rect.Max.X = max(rect.Max.X, vertex.X+1)
		rect.Max.Y = max(rect.Max.Y, vertex.Y+1)
	}

	return rect
}

// frame is what Flush hands the UI thread, the commands since the last Flush
// and whether to clear first. Frames coalesce, so a burst of keystrokes
// presents once with the newest state.
type frame struct {
	clear bool
	cmds  []drawCmd
	// transparency is one minus the window's opacity, so a zero frame is
	// opaque.
	transparency float64
}

// opacity is the window's opacity for this frame, in [0,1].
func (f *frame) opacity() float64 {
	return 1 - f.transparency
}

// FrameStats describes one presented frame's cost and area. Counts, durations
// and rectangles only, nothing about content.
type FrameStats struct {
	// Backend is "direct2d" or "gdi".
	Backend string
	// Commands is the number of primitives painted.
	Commands int
	// Dirty is the changed surface rectangle.
	Dirty image.Rectangle
	// Raster is the paint time.
	Raster time.Duration
	// Present is the time to hand pixels to the compositor.
	Present time.Duration
	// Err is set when the surface failed and couldn't be rebuilt on GDI.
	// Flush returns before the paint, so this is the only place it shows.
	Err error
}

// overlaySurface holds a window's pixels, a DIB for the layered window or a
// DirectComposition swapchain. The window holds the queue and HWND. Overlay UI
// thread only.
type overlaySurface interface {
	// name is reported as FrameStats.Backend.
	name() string
	// render paints and presents a frame. Errors only when the surface is
	// broken, such as a lost device.
	render(f *frame) (FrameStats, error)
	// resize replaces the pixel store for a new window size.
	resize(width, height int) error
	// destroy releases the native resources.
	destroy()
}

// releaseMinArea is the window area in pixels above which hiding frees the
// pixel store. Full screen overlays exceed it. Indicator badges don't.
const releaseMinArea = 512 * 512

// maxRecordedCmds bounds the commands kept for repaint after a release. A
// window past it keeps its pixels.
const maxRecordedCmds = 50000

// OverlayWindow is a fullscreen click-through HWND with per-pixel alpha.
//
// Drawing queues commands. Flush hands them to the overlay UI thread and
// returns at once, so the keyboard hook never waits for pixels.
type OverlayWindow struct {
	mu      sync.Mutex
	hwnd    windows.HWND
	bounds  image.Rectangle
	width   int
	height  int
	visible bool
	dirty   bool
	// scale is the DPI factor of bounds' monitor, refreshed with bounds
	// (dpi.go). Fonts and geometry scale by it. bounds is already physical.
	scale float64

	cmds         []drawCmd
	clearPending bool
	pending      *frame
	renderQueued bool
	// transparency is what SetOpacity set, as frame.transparency.
	transparency float64

	// surface is touched only on the overlay UI thread.
	surface overlaySurface
	// drawn holds commands painted since the last clear. drawnOverflow means
	// it passed maxRecordedCmds. released means the hidden surface freed its
	// pixels, so the next paint regrows it and repaints drawn. UI thread only.
	drawn         []drawCmd
	drawnOverflow bool
	released      bool
	// noDComp is set once DirectComposition failed, so rebuilds skip it.
	// dcompErr holds the cause, logged with the GDI fallback.
	noDComp  bool
	dcompErr error

	observer func(FrameStats)
}

func overlayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	// Click through. WS_EX_TRANSPARENT handles layered windows. The
	// DirectComposition window does the hit test itself.
	if msg == wmNCHitTest {
		return htTransparent
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)

	return ret
}

func registerOverlayWindowClass() error {
	overlayClassOnce.Do(func() {
		className, err := windows.UTF16PtrFromString(overlayClassName)
		if err != nil {
			errOverlayClass = err

			return
		}

		overlayWndProcPtr = syscall.NewCallback(overlayWndProc)
		instance, _, _ := procGetModuleHandleW.Call(0)

		class := wndClassEx{
			cbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
			style:         0,
			lpfnWndProc:   overlayWndProcPtr,
			hInstance:     windows.Handle(instance),
			lpszClassName: className,
		}

		atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&class)))
		if atom == 0 {
			errOverlayClass = fmt.Errorf("RegisterClassExW: %w", err)
		}
	})

	return errOverlayClass
}

// NewOverlayWindow creates an overlay sized to the active monitor.
func NewOverlayWindow() (*OverlayWindow, error) {
	err := registerOverlayWindowClass()
	if err != nil {
		return nil, err
	}

	bounds, err := activeScreenBounds()
	if err != nil {
		return nil, err
	}

	return newOverlayWindowWithBounds(bounds)
}

// NewOverlayWindowAt creates an overlay at the given position and size, for
// small windows like the mode indicator.
func NewOverlayWindowAt(posX, posY, width, height int) (*OverlayWindow, error) {
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("%w: %dx%d", errInvalidOverlayBounds, width, height)
	}

	err := registerOverlayWindowClass()
	if err != nil {
		return nil, err
	}

	return newOverlayWindowWithBounds(image.Rect(posX, posY, posX+width, posY+height))
}

func newOverlayWindowWithBounds(bounds image.Rectangle) (*OverlayWindow, error) {
	overlay := &OverlayWindow{bounds: bounds, scale: DPIScaleAt(rectCenter(bounds))}

	var createErr error

	runOnOverlayUI(func() {
		createErr = overlay.createHWNDLocked()
	})

	if createErr != nil {
		return nil, createErr
	}

	return overlay, nil
}

// HWND returns the native window handle.
func (o *OverlayWindow) HWND() windows.HWND {
	return o.handle()
}

// Healthy reports whether the overlay window is initialized and still valid.
func (o *OverlayWindow) Healthy() bool {
	hwnd := o.handle()
	if hwnd == 0 {
		return false
	}

	ret, _, _ := procIsWindow.Call(uintptr(hwnd))

	return ret != 0
}

// Visible reports whether the overlay HWND is shown.
func (o *OverlayWindow) Visible() bool {
	if o == nil {
		return false
	}

	o.mu.Lock()
	visible := o.visible
	o.mu.Unlock()

	return visible
}

// Bounds returns the overlay rectangle in screen coordinates.
func (o *OverlayWindow) Bounds() image.Rectangle {
	o.mu.Lock()
	defer o.mu.Unlock()

	return o.bounds
}

// Scale returns the window's monitor DPI factor, 1 at 100% and 1.5 at 150%.
// Callers scale fonts, padding, line widths and radii. Positions and bounds are
// already physical.
func (o *OverlayWindow) Scale() float64 {
	o.mu.Lock()
	defer o.mu.Unlock()

	return o.scale
}

// rectCenter returns the point used to find a rectangle's monitor.
func rectCenter(rect image.Rectangle) image.Point {
	return image.Pt(rect.Min.X+rect.Dx()/2, rect.Min.Y+rect.Dy()/2)
}

// DCompError reports why the window fell back to GDI, or nil while
// DirectComposition is in use.
func (o *OverlayWindow) DCompError() error {
	if o == nil {
		return nil
	}

	var err error

	runOnOverlayUI(func() {
		err = o.dcompErr
	})

	return err
}

// Backend returns "direct2d", "gdi", or "" before the window exists.
func (o *OverlayWindow) Backend() string {
	if o == nil {
		return ""
	}

	var name string

	runOnOverlayUI(func() {
		if o.surface != nil {
			name = o.surface.name()
		}
	})

	return name
}

// SetFrameObserver registers a callback for every presented frame's stats. It
// runs on the overlay UI thread, so it must not block or call back into the
// window.
func (o *OverlayWindow) SetFrameObserver(observer func(FrameStats)) {
	if o == nil {
		return
	}

	o.mu.Lock()
	o.observer = observer
	o.mu.Unlock()
}

// SetOpacity fades everything the window draws as one layer, from the next
// frame that draws.
func (o *OverlayWindow) SetOpacity(opacity float64) {
	o.mu.Lock()
	o.transparency = 1 - min(max(opacity, 0), 1)
	o.mu.Unlock()
}

// SetColorBlendRGB does nothing, since the overlay uses per pixel alpha.
func (o *OverlayWindow) SetColorBlendRGB(uint32) {}

// Show displays the overlay without taking focus.
//
// It presents everything queued first, flushed or not. A mode exit queues an
// unflushed clear, and the next mode must not show the old pixels (#1906).
func (o *OverlayWindow) Show() {
	if o == nil {
		return
	}

	runOnOverlayUI(func() {
		if o.hwnd == 0 {
			err := o.createHWNDLocked()
			if err != nil {
				return
			}
		}

		o.mu.Lock()
		o.stageQueuedLocked()
		o.mu.Unlock()

		o.renderPending()

		discardCall(procShowWindow.Call(uintptr(o.hwnd), swShowNoActivate))
		discardCall(procSetWindowPos.Call(
			uintptr(o.hwnd),
			hwndTopMost,
			0,
			0,
			0,
			0,
			swpNoActivate|swpShowWindow|swpNoMove|swpNoSize,
		))

		o.mu.Lock()
		o.visible = true
		o.mu.Unlock()
	})
}

// Hide hides the overlay window without taking focus.
func (o *OverlayWindow) Hide() {
	if o.handle() == 0 {
		return
	}

	runOnOverlayUI(func() {
		discardCall(procShowWindow.Call(uintptr(o.hwnd), swHide))

		o.mu.Lock()
		o.visible = false
		o.mu.Unlock()

		o.releaseSurface()
	})
}

// Clear drops queued commands and empties the surface on the next frame.
func (o *OverlayWindow) Clear() {
	if o == nil {
		return
	}

	o.mu.Lock()
	defer o.mu.Unlock()

	o.cmds = o.cmds[:0]
	o.clearPending = true
	o.dirty = true
}

// ResizeToActiveScreen moves and resizes the overlay to the active monitor.
func (o *OverlayWindow) ResizeToActiveScreen() error {
	if o == nil {
		return errOverlayNil
	}

	bounds, err := activeScreenBounds()
	if err != nil {
		return err
	}

	o.mu.Lock()
	if bounds == o.bounds && o.width == bounds.Dx() && o.height == bounds.Dy() {
		// A scaling change keeps physical bounds. Refresh the factor anyway.
		o.scale = DPIScaleAt(rectCenter(bounds))
		o.mu.Unlock()

		return nil
	}
	o.mu.Unlock()

	return o.ResizeTo(bounds.Min.X, bounds.Min.Y, bounds.Dx(), bounds.Dy())
}

// ResizeTo moves and resizes the overlay, replacing the pixel store as needed.
func (o *OverlayWindow) ResizeTo(posX, posY, width, height int) error {
	if o == nil {
		return errOverlayNil
	}

	if width <= 0 || height <= 0 {
		return fmt.Errorf("%w: %dx%d", errInvalidOverlayBounds, width, height)
	}

	o.mu.Lock()
	sameSize := o.width == width && o.height == height
	o.bounds = image.Rect(posX, posY, posX+width, posY+height)
	o.scale = DPIScaleAt(rectCenter(o.bounds))
	o.width = width
	o.height = height
	o.dirty = true
	o.mu.Unlock()

	if o.handle() == 0 {
		return nil
	}

	var resizeErr error

	runOnOverlayUI(func() {
		flags := uintptr(swpNoActivate)
		if o.Visible() {
			flags |= swpShowWindow
		}

		discardCall(procSetWindowPos.Call(
			uintptr(o.hwnd),
			hwndTopMost,
			uintptr(posX),
			uintptr(posY),
			uintptr(width),
			uintptr(height),
			flags,
		))

		// Indicator badges move to the cursor every tick at the same size, so
		// keep the pixel store. A released surface regrows on its next paint.
		if o.surface != nil && !sameSize && !o.released {
			resizeErr = o.surface.resize(width, height)
		}
	})

	return resizeErr
}

// Destroy releases native overlay resources.
func (o *OverlayWindow) Destroy() {
	if o == nil {
		return
	}

	runOnOverlayUI(func() {
		o.destroyHWNDLocked()
	})
}

// FillRect fills a rectangle with an ARGB color.
func (o *OverlayWindow) FillRect(bounds image.Rectangle, color uint32) {
	if o == nil || bounds.Empty() {
		return
	}

	rect := bounds.Intersect(o.localBounds())
	if rect.Empty() {
		return
	}

	o.queue(drawCmd{kind: drawFill, rect: rect, color: color})
}

// StrokeRect draws a rectangular border with the given ARGB color and width.
func (o *OverlayWindow) StrokeRect(bounds image.Rectangle, color uint32, lineWidth float64) {
	if o == nil || bounds.Empty() || lineWidth <= 0 {
		return
	}

	o.queue(drawCmd{kind: drawStroke, rect: bounds, color: color, width: max(int(lineWidth), 1)})
}

// FillRoundedRect fills a rounded rectangle with an ARGB color.
//
// Unlike FillRect, it queues the rectangle unclipped. The shape comes from its
// center and half extents, so clipping would reshape a badge at the screen
// edge away from its stroke and label. The surface clips when painting.
func (o *OverlayWindow) FillRoundedRect(bounds image.Rectangle, radius float64, color uint32) {
	if o == nil || bounds.Empty() || radius <= 0 {
		o.FillRect(bounds, color)

		return
	}

	if bounds.Intersect(o.localBounds()).Empty() {
		return
	}

	o.queue(drawCmd{
		kind:   drawRoundedFill,
		rect:   bounds,
		color:  color,
		radius: clampRadius(bounds, radius),
	})
}

// clampRadius caps a corner radius at half the smaller side, as Cairo does on
// Linux. Past that the raster fallback draws a diamond.
func clampRadius(bounds image.Rectangle, radius float64) float64 {
	return min(radius, float64(min(bounds.Dx(), bounds.Dy()))/2) //nolint:mnd // half
}

// StrokeRoundedRect draws a rounded rectangular border with the given ARGB
// color, width, and corner radius.
func (o *OverlayWindow) StrokeRoundedRect(
	bounds image.Rectangle,
	radius float64,
	color uint32,
	lineWidth float64,
) {
	if o == nil || bounds.Empty() || lineWidth <= 0 || radius <= 0 {
		o.StrokeRect(bounds, color, lineWidth)

		return
	}

	o.queue(drawCmd{
		kind:   drawRoundedStroke,
		rect:   bounds,
		color:  color,
		radius: clampRadius(bounds, radius),
		width:  max(int(lineWidth), 1),
	})
}

// FillTriangle fills the triangle through the three points with an ARGB color,
// anti-aliased.
//
// Queue order puts a connector triangle over the badge fill. The badge
// stroke, queued after, closes the shared edge.
func (o *OverlayWindow) FillTriangle(vertexA, vertexB, vertexC image.Point, color uint32) {
	if o == nil {
		return
	}

	o.queue(drawCmd{
		kind:     drawTriangle,
		vertices: [triangleVertices]image.Point{vertexA, vertexB, vertexC},
		color:    color,
	})
}

// DrawTextCentered renders centered text inside bounds. Hint labels, badges
// and the monitor select label pass bold, as on macOS.
func (o *OverlayWindow) DrawTextCentered(
	text string,
	bounds image.Rectangle,
	fontFamily string,
	fontSize float64,
	color uint32,
	bold bool,
) {
	o.DrawTextClipped(text, bounds, image.Rectangle{}, fontFamily, fontSize, color, bold)
}

// DrawTextClipped is DrawTextCentered with only the pixels inside clip drawn,
// all of them when clip is empty.
func (o *OverlayWindow) DrawTextClipped(
	text string,
	bounds, clip image.Rectangle,
	fontFamily string,
	fontSize float64,
	color uint32,
	bold bool,
) {
	if o == nil || text == "" || bounds.Empty() {
		return
	}

	if fontFamily == "" {
		fontFamily = defaultOverlayFont
	}

	o.queue(drawCmd{
		kind:     drawText,
		rect:     bounds,
		color:    color,
		text:     text,
		font:     fontFamily,
		fontSize: fontSize,
		bold:     bold,
		clip:     clip,
	})
}

// pointerGlyphDefault is the pointer glyph when the configured char is empty.
const pointerGlyphDefault = "●"

// DrawPointerGlyph queues the grid modes' pointer glyph, centered on center
// in a box of size. Grid and recursive grid both use it.
//
// Half the box is at least 1, so size 0 or 1 still draws. DrawTextCentered
// drops an empty rectangle.
func (o *OverlayWindow) DrawPointerGlyph(
	center image.Point,
	size int,
	char string,
	fontFamily string,
	color uint32,
) {
	if char == "" {
		char = pointerGlyphDefault
	}

	halfSize := max(size/2, 1) //nolint:mnd

	o.DrawTextCentered(
		char,
		image.Rect(center.X-halfSize, center.Y-halfSize, center.X+halfSize, center.Y+halfSize),
		fontFamily,
		float64(size),
		color,
		false,
	)
}

// Flush hands queued commands to the overlay UI thread and returns. A Flush
// while a frame is pending joins it, so the window is at most one paint behind
// and the caller never waits.
func (o *OverlayWindow) Flush() error {
	if o.handle() == 0 {
		return errOverlayNotInit
	}

	o.mu.Lock()

	if !o.stageQueuedLocked() {
		o.mu.Unlock()

		return nil
	}

	enqueue := !o.renderQueued
	o.renderQueued = true
	o.mu.Unlock()

	if enqueue {
		postOnOverlayUI(o.renderPending)
	}

	return nil
}

// stageQueuedLocked moves queued commands and any queued clear into the
// pending frame. False when nothing was queued. Caller holds o.mu.
func (o *OverlayWindow) stageQueuedLocked() bool {
	if !o.dirty {
		return false
	}

	o.dirty = false

	if o.pending == nil {
		o.pending = &frame{}
	}

	if o.clearPending {
		o.pending.clear = true
		o.pending.cmds = o.pending.cmds[:0]
		o.clearPending = false
	}

	o.pending.cmds = append(o.pending.cmds, o.cmds...)
	o.cmds = o.cmds[:0]
	o.pending.transparency = o.transparency

	return true
}

// handle reads the window handle under the lock, since rebuildOnGDI can
// replace it. Callers off the UI thread must use it.
func (o *OverlayWindow) handle() windows.HWND {
	if o == nil {
		return 0
	}

	o.mu.Lock()
	defer o.mu.Unlock()

	return o.hwnd
}

func (o *OverlayWindow) setHandle(hwnd windows.HWND) {
	o.mu.Lock()
	o.hwnd = hwnd
	o.mu.Unlock()
}

func (o *OverlayWindow) queue(cmd drawCmd) {
	o.mu.Lock()
	o.cmds = append(o.cmds, cmd)
	o.dirty = true
	o.mu.Unlock()
}

// releaseSurface shrinks a hidden full screen surface to one pixel, freeing
// about 32 MB per buffer at 4K. UI thread only.
func (o *OverlayWindow) releaseSurface() {
	o.mu.Lock()
	area := o.width * o.height
	o.mu.Unlock()

	if o.surface == nil || o.released || o.drawnOverflow || area < releaseMinArea {
		return
	}

	// A failed shrink may have torn the surface down, so count it as
	// released. The next paint regrows it or rebuilds on GDI.
	_ = o.surface.resize(1, 1)
	o.released = true
}

// restoreSurface regrows a released surface. With repaint it redraws what was
// shown. Callers skip repaint for a clearing frame, or the old overlay would
// show for one frame (#1906). observer gets the repaint like any frame. UI
// thread only.
func (o *OverlayWindow) restoreSurface(repaint bool, observer func(FrameStats)) error {
	if !o.released {
		return nil
	}

	o.mu.Lock()
	width, height := o.width, o.height
	o.mu.Unlock()

	err := o.surface.resize(width, height)
	if err != nil {
		return err
	}

	o.released = false

	if !repaint || len(o.drawn) == 0 {
		return nil
	}

	stats, err := o.surface.render(o.repaintFrame())
	if err == nil && observer != nil {
		observer(stats)
	}

	return err
}

// record keeps a painted frame's commands for restoreSurface. UI thread only.
func (o *OverlayWindow) record(painted *frame) {
	if painted.clear {
		o.drawn = o.drawn[:0]
		o.drawnOverflow = false
	}

	if o.drawnOverflow {
		return
	}

	if len(o.drawn)+len(painted.cmds) > maxRecordedCmds {
		o.drawn = nil
		o.drawnOverflow = true

		return
	}

	o.drawn = append(o.drawn, painted.cmds...)
}

// renderPending paints and presents the waiting frame, if any. UI thread only.
// repaintFrame repaints everything drawn since the last clear, at the
// window's opacity. Overlay UI thread only, since it reads o.drawn.
func (o *OverlayWindow) repaintFrame() *frame {
	o.mu.Lock()
	transparency := o.transparency
	o.mu.Unlock()

	return &frame{clear: true, cmds: o.drawn, transparency: transparency}
}

func (o *OverlayWindow) renderPending() {
	o.mu.Lock()
	pending := o.pending
	o.pending = nil
	o.renderQueued = false
	observer := o.observer
	o.mu.Unlock()

	if o.surface == nil {
		return
	}

	repaint := pending == nil || !pending.clear

	restoreErr := o.restoreSurface(repaint, observer)
	if restoreErr != nil {
		// Regrow failed like a lost device. Rebuild on GDI and repaint.
		if o.rebuildOnGDI(restoreErr) != nil {
			return
		}

		if repaint && len(o.drawn) > 0 {
			_, _ = o.surface.render(o.repaintFrame())
		}
	}

	if pending == nil {
		return
	}

	stats, err := o.surface.render(pending)
	if err != nil {
		// Surface gone, likely a lost device. Repaint the frame on GDI, over
		// what was shown when the frame does not clear.
		rebuildErr := o.rebuildOnGDI(err)
		if rebuildErr != nil {
			stats = FrameStats{Err: fmt.Errorf("%w; rebuilding on gdi: %w", err, rebuildErr)}
		} else {
			if !pending.clear && len(o.drawn) > 0 {
				_, _ = o.surface.render(o.repaintFrame())
			}

			stats, err = o.surface.render(pending)
			if err != nil {
				stats = FrameStats{Backend: o.surface.name(), Err: err}
			}
		}
	}

	if stats.Err == nil {
		o.record(pending)
	}

	if observer != nil {
		observer(stats)
	}
}

// rebuildOnGDI recreates the window on the GDI surface, keeping visibility.
// reason is kept for DCompError. UI thread only.
func (o *OverlayWindow) rebuildOnGDI(reason error) error {
	o.mu.Lock()
	visible := o.visible
	o.mu.Unlock()

	o.destroyHWNDLocked()
	o.noDComp = true
	o.dcompErr = reason

	err := o.createHWNDLocked()
	if err != nil {
		return err
	}

	if visible {
		discardCall(procShowWindow.Call(uintptr(o.hwnd), swShowNoActivate))
		discardCall(procSetWindowPos.Call(
			uintptr(o.hwnd),
			hwndTopMost,
			0,
			0,
			0,
			0,
			swpNoActivate|swpShowWindow|swpNoMove|swpNoSize,
		))
	}

	return nil
}

// createHWNDLocked creates the window and its surface. UI thread only.
//
// DirectComposition is tried first where built. Its window isn't layered, so
// on failure the HWND is replaced with a new layered window for GDI.
func (o *OverlayWindow) createHWNDLocked() error {
	// Start from a bounds snapshot. createWindowWithSurface applies any
	// ResizeTo recorded meanwhile.
	o.mu.Lock()
	bounds := o.bounds
	o.mu.Unlock()

	if afterBoundsSnapshot != nil {
		afterBoundsSnapshot(o)
	}

	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return fmt.Errorf("%w: %v", errInvalidOverlayBounds, bounds)
	}

	if !o.noDComp {
		err := dcompUnavailable()
		if err == nil {
			// Layered too, since WS_EX_TRANSPARENT passes input to other
			// processes only on a layered window. Without a redirection bitmap
			// it doesn't change drawing.
			err = o.createWindowWithSurface(
				bounds,
				wsExNoRedirectionBitmap|wsExLayered,
				newDCompSurface,
			)
			if err == nil {
				return nil
			}
		}

		o.noDComp = true
		o.dcompErr = err
	}

	return o.createWindowWithSurface(bounds, wsExLayered, newGDISurface)
}

func (o *OverlayWindow) createWindowWithSurface(
	bounds image.Rectangle,
	exStyle uintptr,
	newSurface func(hwnd windows.HWND, width, height int) (overlaySurface, error),
) error {
	className, err := windows.UTF16PtrFromString(overlayClassName)
	if err != nil {
		return err
	}

	width, height := bounds.Dx(), bounds.Dy()

	hwnd, _, err := procCreateWindowExW.Call(
		exStyle|wsExTransparent|wsExTopmost|wsExToolWindow|wsExNoActivate,
		uintptr(unsafe.Pointer(className)),
		0,
		wsPopup,
		uintptr(bounds.Min.X),
		uintptr(bounds.Min.Y),
		uintptr(width),
		uintptr(height),
		0,
		0,
		moduleHandle(),
		0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW: %w", err)
	}

	// Disable the DWM hide fade. A Show during it brings back the old frame
	// (#1906).
	disabled := int32(1)
	discardCall(procDwmSetWindowAttribute.Call(
		hwnd,
		dwmTransitionsForceDisabled,
		uintptr(unsafe.Pointer(&disabled)),
		unsafe.Sizeof(disabled),
	))

	// A layered window is invisible until it has attributes. GDI sets them per
	// UpdateLayeredWindow. The DirectComposition window is made opaque once
	// here, and its frames carry the alpha.
	if exStyle&wsExNoRedirectionBitmap != 0 {
		discardCall(procSetLayeredWindowAttributes.Call(hwnd, 0, layeredOpaque, lwaAlpha))
	}

	surface, err := newSurface(windows.HWND(hwnd), width, height)
	if err != nil {
		discardCall(procDestroyWindow.Call(hwnd))

		return err
	}

	// Apply bounds a ResizeTo recorded while the handle was 0, before any
	// caller sees the handle. The same section sets handle and size, so a
	// caller reading the handle reads its size too.
	for {
		o.mu.Lock()

		current := o.bounds
		if current == bounds {
			o.hwnd = windows.HWND(hwnd)
			o.width = width
			o.height = height
			o.mu.Unlock()

			break
		}

		o.mu.Unlock()

		discardCall(procSetWindowPos.Call(
			hwnd,
			hwndTopMost,
			uintptr(current.Min.X),
			uintptr(current.Min.Y),
			uintptr(current.Dx()),
			uintptr(current.Dy()),
			swpNoActivate,
		))

		if current.Size() != bounds.Size() {
			err = surface.resize(current.Dx(), current.Dy())
			if err != nil {
				surface.destroy()
				discardCall(procDestroyWindow.Call(hwnd))

				return err
			}
		}

		bounds = current
		width, height = current.Dx(), current.Dy()
	}

	o.surface = surface
	o.released = false

	registerOwnWindow(hwnd)

	discardCall(procSetWindowPos.Call(
		hwnd,
		hwndTopMost,
		0,
		0,
		0,
		0,
		swpNoActivate|swpNoMove|swpNoSize,
	))
	discardCall(procShowWindow.Call(hwnd, swHide))

	o.mu.Lock()
	o.visible = false
	o.mu.Unlock()

	return nil
}

func (o *OverlayWindow) destroyHWNDLocked() {
	if o.surface != nil {
		o.surface.destroy()
		o.surface = nil
	}

	if hwnd := o.handle(); hwnd != 0 {
		unregisterOwnWindow(uintptr(hwnd))
		discardCall(procDestroyWindow.Call(uintptr(hwnd)))
		o.setHandle(0)
	}
}

func (o *OverlayWindow) localBounds() image.Rectangle {
	o.mu.Lock()
	defer o.mu.Unlock()

	return image.Rect(0, 0, o.width, o.height)
}

func clamp(val, maxVal int) int {
	if val < 0 {
		return 0
	}

	if val > maxVal {
		return maxVal
	}

	return val
}

func moduleHandle() uintptr {
	handle, _, _ := procGetModuleHandleW.Call(0)

	return handle
}

func discardCall(uintptr, uintptr, error) {}
