#include "screencapture.h"

#include <sys/mman.h>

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

static size_t neru_capture_size(int width, int height) { return (size_t)width * (size_t)height * 4u; }

unsigned char *neru_capture_alloc(int width, int height) {
	void *pixels =
	    mmap(NULL, neru_capture_size(width, height), PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);

	return pixels == MAP_FAILED ? NULL : pixels;
}

void neru_capture_free(NeruCapture *capture) {
	if (!capture || !capture->pixels) {
		return;
	}

	size_t size = neru_capture_size(capture->width, capture->height);

	neru_capture_wipe(capture->pixels, size);
	munmap(capture->pixels, size);

	capture->pixels = NULL;
	capture->width = 0;
	capture->height = 0;
}
