#ifndef WLROOTS_SCREENCOPY_H
#define WLROOTS_SCREENCOPY_H

#include "screencapture.h"

// Captures [x, y, w, h], in xdg_output logical space, through
// wlr-screencopy-unstable-v1. The region must lie in one output, else
// NERU_CAPTURE_ERR_NO_OUTPUT. Scaled outputs return physical pixels. Uses its
// own wl_display, since wlroots_client.c's dispatch thread does its reads.
// transform gets wl_output.transform for the caller to undo. timeout_ms bounds
// the exchange. On NERU_CAPTURE_OK the caller frees out with neru_capture_free.
int neru_screencopy_capture_region(int x, int y, int w, int h, int timeout_ms, NeruCapture *out, int *transform);

#endif /* WLROOTS_SCREENCOPY_H */
