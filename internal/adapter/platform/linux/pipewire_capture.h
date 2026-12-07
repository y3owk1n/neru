#ifndef PIPEWIRE_CAPTURE_H
#define PIPEWIRE_CAPTURE_H

#include "screencapture.h"

// KDE Plasma capture backend. Reads one frame off the PipeWire node of an
// xdg-desktop-portal ScreenCast session, since KWin has no usable screencopy.
// The node and monitor position come from Go (portal_screencast.go).
//
// Privacy: only the crop is copied, the mapping goes straight back to
// PipeWire, nothing is written out, and neru_capture_free wipes the crop.

typedef struct {
	// PipeWire remote from org.freedesktop.portal.ScreenCast.OpenPipeWireRemote.
	// neru_pipewire_capture takes it and closes it on every path.
	int fd;
	// PipeWire node the portal named for the monitor.
	unsigned int node_id;
	// Rectangle to return, in the monitor's logical coordinates with its top
	// left as origin.
	int x;
	int y;
	int w;
	int h;
	// Monitor's logical size, which maps the rectangle to physical pixels on a
	// scaled output. Zero means the portal gave no size and the frame is
	// treated as unscaled.
	int logical_width;
	int logical_height;
	// Bounds the wait for a frame.
	int timeout_ms;
} NeruPipewireRequest;

// Reads one frame off request->node_id and fills out with the requested
// rectangle, in NeruCapture's RGBA8888 layout.
//
// On a scaled output the result is in physical pixels, larger than the logical
// rectangle by the scale. A crop outside the frame is NERU_CAPTURE_ERR_REGION.
//
// Returns NERU_CAPTURE_OK or a NERU_CAPTURE_ERR_* code.
int neru_pipewire_capture(const NeruPipewireRequest *request, NeruCapture *out);

#endif /* PIPEWIRE_CAPTURE_H */
