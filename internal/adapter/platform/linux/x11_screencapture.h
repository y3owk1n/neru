#ifndef X11_SCREENCAPTURE_H
#define X11_SCREENCAPTURE_H

#include "screencapture.h"

// neru_x11_capture_region reads the pixels inside the rectangle [x, y, w, h]
// back from the root window with XGetImage.
//
// Coordinates are root window space, which is Neru's shared space. A rectangle
// not wholly inside the root window returns NERU_CAPTURE_ERR_REGION. XGetImage
// fails with BadMatch for it, and clipping would move the frame's top left.
//
// Returns NERU_CAPTURE_OK and fills out on success, one of the NERU_CAPTURE_ERR_*
// codes otherwise. On success the caller owns out and must release it with
// neru_capture_free.
int neru_x11_capture_region(int x, int y, int w, int h, NeruCapture *out);

#endif /* X11_SCREENCAPTURE_H */
