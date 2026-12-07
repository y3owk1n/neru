#include "x11_screencapture.h"

#include "screencapture.h"
#include "x11_error_trap.h"

#include <X11/Xlib.h>
#include <X11/Xutil.h>
#include <stdint.h>
#include <stdlib.h>

// XGetImage fails with BadMatch for a rectangle outside the drawable, which a
// hotplug can cause, and Xlib's default handler exits on it. The capture runs
// inside the shared error trap (x11_error_trap.h).

// neru_x11_mask_shift returns how far right a channel mask sits.
static int neru_x11_mask_shift(unsigned long mask) {
	int shift = 0;

	if (!mask) {
		return 0;
	}

	while (!(mask & 1UL)) {
		mask >>= 1;
		shift++;
	}

	return shift;
}

// neru_x11_mask_width returns how many bits are set in a channel mask.
static int neru_x11_mask_width(unsigned long mask) {
	int bits = 0;

	while (mask) {
		bits += (int)(mask & 1UL);
		mask >>= 1;
	}

	return bits;
}

// neru_x11_channel extracts one 8-bit channel from a raw pixel. Narrower
// channels (16-bit displays) are scaled up. Vision reads shapes and text, so
// exact colours don't matter.
static unsigned char neru_x11_channel(unsigned long pixel, unsigned long mask, int shift, int bits) {
	if (!mask || bits <= 0) {
		return 0;
	}

	unsigned long value = (pixel & mask) >> shift;

	if (bits >= 8) {
		return (unsigned char)(value >> (bits - 8));
	}

	unsigned long max = (1UL << bits) - 1UL;

	return (unsigned char)((value * 255UL) / max);
}

// neru_x11_read_pixel returns the raw pixel at (col, row). 32 bpp, the modern
// TrueColor case, is read straight from the image data. XGetPixel costs tens
// of ms on a full screen grab.
static unsigned long neru_x11_read_pixel(XImage *image, int col, int row, int direct) {
	if (!direct) {
		return XGetPixel(image, col, row);
	}

	const unsigned char *src =
	    (const unsigned char *)image->data + (size_t)row * (size_t)image->bytes_per_line + (size_t)col * 4u;

	if (image->byte_order == LSBFirst) {
		return (unsigned long)src[0] | ((unsigned long)src[1] << 8) | ((unsigned long)src[2] << 16) |
		       ((unsigned long)src[3] << 24);
	}

	return (unsigned long)src[3] | ((unsigned long)src[2] << 8) | ((unsigned long)src[1] << 16) |
	       ((unsigned long)src[0] << 24);
}

// neru_x11_capture_convert turns an XImage into the packed RGBA8888 buffer the
// Go side expects.
static int neru_x11_capture_convert(XImage *image, int width, int height, NeruCapture *out) {
	if (!image->red_mask || !image->green_mask || !image->blue_mask) {
		// PseudoColor visual. Pixels are colormap indexes and the masks are
		// zero, so refuse.
		return NERU_CAPTURE_ERR_FORMAT;
	}

	size_t size = (size_t)width * (size_t)height * 4u;

	unsigned char *pixels = malloc(size);
	if (!pixels) {
		return NERU_CAPTURE_ERR_ALLOC;
	}

	int red_shift = neru_x11_mask_shift(image->red_mask);
	int red_bits = neru_x11_mask_width(image->red_mask);
	int green_shift = neru_x11_mask_shift(image->green_mask);
	int green_bits = neru_x11_mask_width(image->green_mask);
	int blue_shift = neru_x11_mask_shift(image->blue_mask);
	int blue_bits = neru_x11_mask_width(image->blue_mask);

	int direct = image->bits_per_pixel == 32;

	for (int row = 0; row < height; row++) {
		unsigned char *dst = pixels + (size_t)row * (size_t)width * 4u;

		for (int col = 0; col < width; col++) {
			unsigned long pixel = neru_x11_read_pixel(image, col, row, direct);

			dst[0] = neru_x11_channel(pixel, image->red_mask, red_shift, red_bits);
			dst[1] = neru_x11_channel(pixel, image->green_mask, green_shift, green_bits);
			dst[2] = neru_x11_channel(pixel, image->blue_mask, blue_shift, blue_bits);
			dst[3] = 0xFF;
			dst += 4;
		}
	}

	out->pixels = pixels;
	out->width = width;
	out->height = height;

	return NERU_CAPTURE_OK;
}

int neru_x11_capture_region(int x, int y, int w, int h, NeruCapture *out) {
	int begin = neru_capture_begin(out, w, h);
	if (begin != NERU_CAPTURE_OK) {
		return begin;
	}

	if (!getenv("DISPLAY")) {
		return NERU_CAPTURE_ERR_NO_DISPLAY;
	}

	// Each thread in this package opens its own Display, so XInitThreads
	// isn't needed.
	Display *display = XOpenDisplay(NULL);
	if (!display) {
		return NERU_CAPTURE_ERR_NO_DISPLAY;
	}

	Window root = DefaultRootWindow(display);

	XWindowAttributes attrs;
	if (!XGetWindowAttributes(display, root, &attrs)) {
		XCloseDisplay(display);

		return NERU_CAPTURE_ERR_FAILED;
	}

	// Out of bounds fails. See the header.
	if (x < 0 || y < 0 || x + w > attrs.width || y + h > attrs.height) {
		XCloseDisplay(display);

		return NERU_CAPTURE_ERR_REGION;
	}

	neru_x11_error_trap_begin(display);

	XImage *image = XGetImage(display, root, x, y, (unsigned int)w, (unsigned int)h, AllPlanes, ZPixmap);

	int failed = neru_x11_error_trap_end(display);

	if (!image || failed) {
		if (image) {
			XDestroyImage(image);
		}

		XCloseDisplay(display);

		return NERU_CAPTURE_ERR_FAILED;
	}

	int status = neru_x11_capture_convert(image, w, h, out);

	// XDestroyImage frees image->data, which held screen pixels, so wipe it first.
	if (image->data) {
		neru_capture_wipe((unsigned char *)image->data, (size_t)image->bytes_per_line * (size_t)image->height);
	}

	XDestroyImage(image);
	XCloseDisplay(display);

	return status;
}
