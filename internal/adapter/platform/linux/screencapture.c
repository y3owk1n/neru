#include "screencapture.h"

#include <stdlib.h>

void neru_capture_wipe(unsigned char *buf, size_t size) {
	if (!buf) {
		return;
	}

	// volatile keeps the compiler from dropping stores to memory about to be
	// freed.
	volatile unsigned char *cursor = buf;

	while (size--) {
		*cursor++ = 0;
	}
}

int neru_capture_begin(NeruCapture *out, int w, int h) {
	if (!out) {
		return NERU_CAPTURE_ERR_REGION;
	}

	out->pixels = NULL;
	out->width = 0;
	out->height = 0;

	if (w <= 0 || h <= 0) {
		return NERU_CAPTURE_ERR_REGION;
	}

	return NERU_CAPTURE_OK;
}

void neru_capture_free(NeruCapture *capture) {
	if (!capture || !capture->pixels) {
		return;
	}

	size_t size = (size_t)capture->width * (size_t)capture->height * 4u;

	neru_capture_wipe(capture->pixels, size);
	free(capture->pixels);

	capture->pixels = NULL;
	capture->width = 0;
	capture->height = 0;
}
