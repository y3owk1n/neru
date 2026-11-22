#import <CoreGraphics/CoreGraphics.h>

// Screen capture through ScreenCaptureKit, for the vision adapter's
// detectors and line reads. Text recognition runs in Go (yomi), not here.

// Returns 1 when two captures hold the same pixels. Used to wait for the screen
// to stop changing.
int NeruImagesEqual(CGImageRef first, CGImageRef second);

// Captures the main display. Caller must CFRelease.
CGImageRef NeruCaptureScreen(void);

// Captures the display holding rect (global top-left points) and writes its
// bounds to outBounds. Waits up to timeoutMS. Returns NULL on failure or
// timeout. Caller must CFRelease.
CGImageRef NeruCaptureDisplayContaining(CGRect rect, CGRect *outBounds, int64_t timeoutMS);

// Captures rect (global top-left points) clipped to its display, at its point
// size, and writes the captured part to outCaptured. Caches the shareable
// content list. Returns NULL before macOS 14, on failure or after timeoutMS.
// Callers fall back to NeruCaptureDisplayContaining. Caller must CFRelease.
CGImageRef NeruCaptureRect(CGRect rect, CGRect *outCaptured, int64_t timeoutMS);

// NeruCaptureRectAtScale is NeruCaptureRect at scale, for reading small text.
CGImageRef NeruCaptureRectAtScale(CGRect rect, double scale, CGRect *outCaptured, int64_t timeoutMS);

// Makes a 32-bit little-endian premultiplied BGRA context over data. The flags
// are built in C because SDKs disagree on the parameter type (uint32_t vs
// CGBitmapInfo) and cgo only takes one. Returns NULL on failure. Caller
// releases it.
CGContextRef NeruCreateBGRABitmapContext(void *data, size_t width, size_t height, size_t stride, CGColorSpaceRef space);
