#ifndef X11_OVERLAY_H
#define X11_OVERLAY_H

#include "badge_paint.h"

#include <X11/Xlib.h>
#include <cairo/cairo.h>

// Indicator badge in its own override redirect window beside the overlay, so
// moving or hiding it leaves the overlay's drawing alone. A sibling, since a
// child's pixels replace the overlay's without blending, and moving it exposes
// the overlay's transparent background.
typedef struct {
	Window window;
	cairo_surface_t *surface;
	NeruBadgeLook look;   // what the window holds, family resolved
	NeruBadgeLook asked;  // what the caller asked for
	int x, y;             // window position, device pixels
	int painted;
	int visible;
	int blanked;  // taken off for a capture, to restore after
} NeruX11Badge;

typedef struct {
	Display *display;
	int screen;
	Window root;
	Window window;
	Visual *visual;
	Colormap colormap;
	cairo_surface_t *surface;
	cairo_t *cr;
	int width;
	int height;
	int mapped;  // overlay window shown, so badges may be too

	NeruX11Badge badges[NERU_BADGE_SLOTS];
} NeruX11Overlay;

NeruX11Overlay *neru_x11_overlay_new(void);
void neru_x11_overlay_destroy(NeruX11Overlay *overlay);
void neru_x11_overlay_show(NeruX11Overlay *overlay);
void neru_x11_overlay_hide(NeruX11Overlay *overlay);
void neru_x11_overlay_clear(NeruX11Overlay *overlay);
// Copies the overlay window into a pixmap, clears the window and syncs, so the
// server has the clear before a capture on another connection. Sets
// *composited when a compositing manager runs, whose repaint the capture must
// wait for. Returns the copy for neru_x11_overlay_unblank, or NULL when the
// window is off screen. Also NULL with *failed set and the window untouched
// when the copy fails. A positive width and height clear only that rectangle.
cairo_surface_t *neru_x11_overlay_blank(
    NeruX11Overlay *overlay, int x, int y, int width, int height, int *composited, int *failed);
void neru_x11_overlay_unblank(NeruX11Overlay *overlay, cairo_surface_t *saved);
// Reports whether a compositing manager is running. Without one the
// server keeps no window pixels, so a badge moving off the overlay exposes the
// overlay's background.
int neru_x11_overlay_composited(NeruX11Overlay *overlay);
void neru_x11_overlay_clear_buffered(NeruX11Overlay *overlay);
void neru_x11_overlay_clear_rect(NeruX11Overlay *overlay, int x, int y, int width, int height);
void neru_x11_overlay_resize(NeruX11Overlay *overlay);
void neru_x11_overlay_rect(
    NeruX11Overlay *overlay, double x, double y, double width, double height, unsigned int fill, unsigned int stroke,
    double stroke_width);
void neru_x11_overlay_rounded_rect(
    NeruX11Overlay *overlay, double x, double y, double width, double height, double radius, unsigned int fill,
    unsigned int stroke, double stroke_width, double opacity);
void neru_x11_overlay_hint_badge(
    NeruX11Overlay *overlay, double x, double y, double width, double height, double radius, int edge, double a_left,
    double a_right, double tip_x, double tip_y, unsigned int fill, unsigned int stroke, double stroke_width);
// Draws text centered on x, y. Its leading bytes matched, a prefix of text,
// draw in matched_color.
void neru_x11_overlay_text(
    NeruX11Overlay *overlay, const char *text, const char *matched, const char *font_family, double x, double y,
    double font_size, unsigned int color, unsigned int matched_color, int bold);
void neru_x11_overlay_flush(NeruX11Overlay *overlay);
// Shows look in badge slot with its top left at (x, y) in device pixels, and
// reports whether it's on screen. Paints only when look changed. Shows nothing
// while the overlay window is hidden.
int neru_x11_overlay_badge(NeruX11Overlay *overlay, int slot, int x, int y, const NeruBadgeLook *look);
// Takes badge slot off the screen.
void neru_x11_overlay_hide_badge(NeruX11Overlay *overlay, int slot);
// Desktop wide HiDPI scale from Xft.dpi, clamped to [1.0, 4.0], or 1.0 when
// unset. X11 has no per monitor scale.
double neru_x11_overlay_scale(NeruX11Overlay *overlay);

#endif /* X11_OVERLAY_H */
