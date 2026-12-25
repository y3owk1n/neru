#ifndef SCREENCAPTURE_H
#define SCREENCAPTURE_H

#include <stddef.h>

// Result type and status codes shared by the Linux capture backends.
//
// Privacy: capture buffers hold screen content. Nothing here writes it
// anywhere but the caller's buffer, and neru_capture_free wipes that buffer.

#define NERU_CAPTURE_OK 0
// No display server ($DISPLAY and $WAYLAND_DISPLAY unset, or refused).
#define NERU_CAPTURE_ERR_NO_DISPLAY 1
// The compositor lacks a protocol this backend needs.
#define NERU_CAPTURE_ERR_NO_PROTOCOL 2
// No output contains the requested region.
#define NERU_CAPTURE_ERR_NO_OUTPUT 3
// The region is empty, or falls entirely outside the screen.
#define NERU_CAPTURE_ERR_REGION 4
// The display server offered a pixel format we can't convert.
#define NERU_CAPTURE_ERR_FORMAT 5
// Out of memory, or the shared memory buffer couldn't be created.
#define NERU_CAPTURE_ERR_ALLOC 6
// The display server accepted the request, then failed the copy.
#define NERU_CAPTURE_ERR_FAILED 7
// No answer within the caller's budget.
#define NERU_CAPTURE_ERR_TIMEOUT 8

typedef struct {
	// width*height*4 bytes of RGBA8888, no row padding, matching Go's
	// image.RGBA for a single copy. Alpha is always 0xFF, since image.RGBA is
	// premultiplied and a source alpha would darken it.
	unsigned char *pixels;
	int width;
	int height;
} NeruCapture;

// Allocates a capture's pixels, or returns NULL. Uses mmap, since glibc keeps
// freed blocks this size for reuse.
unsigned char *neru_capture_alloc(int width, int height);

// Wipes and releases a capture. Safe on a zeroed struct.
void neru_capture_free(NeruCapture *capture);

// Zeroes out and validates the requested rectangle, so a caller never sees a
// stale pointer beside an error. Returns NERU_CAPTURE_OK when the request is
// worth sending.
int neru_capture_begin(NeruCapture *out, int w, int h);

// Zeroes size bytes of buf through a volatile pointer so the write isn't
// elided. For backend scratch buffers.
void neru_capture_wipe(unsigned char *buf, size_t size);

#endif /* SCREENCAPTURE_H */
