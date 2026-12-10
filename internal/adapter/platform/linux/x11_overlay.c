#include "x11_overlay.h"

#include "font_fallback.h"
#include "x11_system.h"

#include <X11/Xatom.h>
#include <X11/Xlib.h>
#include <X11/Xutil.h>
#include <X11/extensions/Xfixes.h>
#include <X11/extensions/shape.h>
#include <cairo/cairo-xlib.h>
#include <cairo/cairo.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

// Paints the badge's look into its window.
static void neru_x11_badge_paint(NeruX11Badge *badge) {
	cairo_t *cr = cairo_create(badge->surface);
	neru_badge_paint(cr, &badge->look);
	cairo_destroy(cr);
	cairo_surface_flush(badge->surface);
}

static Visual *neru_x11_argb_visual(Display *display, int screen) {
	XVisualInfo vinfo;
	if (XMatchVisualInfo(display, screen, 32, TrueColor, &vinfo)) {
		return vinfo.visual;
	}
	return DefaultVisual(display, screen);
}

// X window height for a screen height. One row more, see XCreateWindow below.
static unsigned int neru_x11_overlay_window_height(int height) { return (unsigned int)height + 1u; }

NeruX11Overlay *neru_x11_overlay_new(void) {
	Display *display = XOpenDisplay(NULL);
	if (display == NULL) {
		return NULL;
	}

	NeruX11Overlay *overlay = calloc(1, sizeof(NeruX11Overlay));
	if (!overlay) {
		XCloseDisplay(display);
		return NULL;
	}
	overlay->display = display;
	overlay->screen = DefaultScreen(display);
	overlay->root = RootWindow(display, overlay->screen);
	overlay->visual = neru_x11_argb_visual(display, overlay->screen);
	overlay->width = DisplayWidth(display, overlay->screen);
	overlay->height = DisplayHeight(display, overlay->screen);
	overlay->colormap = XCreateColormap(display, overlay->root, overlay->visual, AllocNone);

	XSetWindowAttributes attrs;
	attrs.override_redirect = True;
	attrs.colormap = overlay->colormap;
	attrs.background_pixel = 0;
	attrs.border_pixel = 0;
	// No events. Nothing reads this queue, so Expose events would pile up on
	// every map and resize.
	attrs.event_mask = NoEventMask;

	// One row taller than the screen on purpose. Mutter treats an override
	// redirect window matching a monitor as fullscreen, and GNOME Shell hides
	// its top bar while it's mapped. The extra row hangs off the bottom.
	overlay->window = XCreateWindow(
	    display, overlay->root, 0, 0, overlay->width, neru_x11_overlay_window_height(overlay->height), 0, 32,
	    InputOutput, overlay->visual, CWOverrideRedirect | CWColormap | CWBackPixel | CWBorderPixel | CWEventMask,
	    &attrs);

	// WM_CLASS and a name so compositors, picom rules and WM scripts can
	// target the overlay. Same "neru-overlay" identity on every backend
	// (docs/contributing/platform-internals.md, Window identity).
	XClassHint class_hint = {.res_name = "neru-overlay", .res_class = "neru-overlay"};
	XSetClassHint(display, overlay->window, &class_hint);
	XStoreName(display, overlay->window, "neru-overlay");

	Atom dock = XInternAtom(display, "_NET_WM_WINDOW_TYPE_DOCK", False);
	Atom window_type = XInternAtom(display, "_NET_WM_WINDOW_TYPE", False);
	XChangeProperty(display, overlay->window, window_type, XA_ATOM, 32, PropModeReplace, (unsigned char *)&dock, 1);

	Atom state = XInternAtom(display, "_NET_WM_STATE", False);
	Atom above = XInternAtom(display, "_NET_WM_STATE_ABOVE", False);
	XChangeProperty(display, overlay->window, state, XA_ATOM, 32, PropModeReplace, (unsigned char *)&above, 1);

	XserverRegion region = XFixesCreateRegion(display, NULL, 0);
	XFixesSetWindowShapeRegion(display, overlay->window, ShapeInput, 0, 0, region);
	XFixesDestroyRegion(display, region);

	overlay->surface = cairo_xlib_surface_create(
	    display, overlay->window, overlay->visual, overlay->width, neru_x11_overlay_window_height(overlay->height));
	overlay->cr = cairo_create(overlay->surface);
	XFlush(display);

	return overlay;
}

void neru_x11_overlay_destroy(NeruX11Overlay *overlay) {
	if (overlay == NULL) {
		return;
	}
	for (int b = 0; b < NERU_BADGE_SLOTS; b++) {
		NeruX11Badge *badge = &overlay->badges[b];
		if (badge->surface != NULL)
			cairo_surface_destroy(badge->surface);
		if (badge->window != 0)
			XDestroyWindow(overlay->display, badge->window);
	}
	if (overlay->cr != NULL) {
		cairo_destroy(overlay->cr);
	}
	if (overlay->surface != NULL) {
		cairo_surface_destroy(overlay->surface);
	}
	if (overlay->window != 0) {
		XDestroyWindow(overlay->display, overlay->window);
	}
	if (overlay->colormap != 0) {
		XFreeColormap(overlay->display, overlay->colormap);
	}
	if (overlay->display != NULL) {
		XCloseDisplay(overlay->display);
	}
	free(overlay);
}

void neru_x11_overlay_show(NeruX11Overlay *overlay) {
	XMapRaised(overlay->display, overlay->window);
	overlay->mapped = 1;
	// Raising the overlay covered the badges, so raise them back above it.
	for (int b = 0; b < NERU_BADGE_SLOTS; b++) {
		if (overlay->badges[b].visible)
			XRaiseWindow(overlay->display, overlay->badges[b].window);
	}
	XFlush(overlay->display);
}

// Synced, since a capture reads the root window on another connection and
// only a round trip makes the server unmap first.
void neru_x11_overlay_hide(NeruX11Overlay *overlay) {
	XUnmapWindow(overlay->display, overlay->window);
	overlay->mapped = 0;
	// Badges are separate windows, so hide them too.
	for (int b = 0; b < NERU_BADGE_SLOTS; b++) {
		NeruX11Badge *badge = &overlay->badges[b];
		if (badge->visible)
			XUnmapWindow(overlay->display, badge->window);
		badge->visible = 0;
		badge->blanked = 0;
	}
	XSync(overlay->display, False);
}

// Reports whether a compositing manager owns _NET_WM_CM_S<n>. Captures then
// read its painted output, which lags the server by a repaint.
int neru_x11_overlay_composited(NeruX11Overlay *overlay) {
	char name[32];
	snprintf(name, sizeof(name), "_NET_WM_CM_S%d", overlay->screen);
	Atom selection = XInternAtom(overlay->display, name, False);

	return XGetSelectionOwner(overlay->display, selection) != None;
}

cairo_surface_t *neru_x11_overlay_blank(
    NeruX11Overlay *overlay, int x, int y, int width, int height, int *composited, int *failed) {
	*composited = 0;
	*failed = 0;
	if (overlay == NULL) {
		return NULL;
	}

	XWindowAttributes attrs;
	if (!XGetWindowAttributes(overlay->display, overlay->window, &attrs) || attrs.map_state != IsViewable) {
		return NULL;
	}

	// The copy stays on the server as a pixmap, so no screen image crosses
	// the connection.
	cairo_surface_flush(overlay->surface);
	cairo_surface_t *saved = cairo_surface_create_similar(
	    overlay->surface, CAIRO_CONTENT_COLOR_ALPHA, overlay->width,
	    (int)neru_x11_overlay_window_height(overlay->height));
	cairo_t *cr = cairo_create(saved);
	cairo_set_operator(cr, CAIRO_OPERATOR_SOURCE);
	cairo_set_source_surface(cr, overlay->surface, 0, 0);
	cairo_paint(cr);
	cairo_status_t copied = cairo_status(cr);
	cairo_destroy(cr);
	cairo_surface_flush(saved);

	// Without a good copy there's nothing to restore, so leave the window and
	// fail the capture.
	if (copied != CAIRO_STATUS_SUCCESS || cairo_surface_status(saved) != CAIRO_STATUS_SUCCESS) {
		cairo_surface_destroy(saved);
		*failed = 1;

		return NULL;
	}

	if (width > 0 && height > 0)
		neru_x11_overlay_clear_rect(overlay, x, y, width, height);
	else
		neru_x11_overlay_clear(overlay);
	// Badges are separate windows, so clear each one too. Clear them since a
	// compositor may fade an unmap across the capture.
	for (int b = 0; b < NERU_BADGE_SLOTS; b++) {
		NeruX11Badge *badge = &overlay->badges[b];
		if (!badge->visible)
			continue;
		int bw = badge->look.width + 2 * badge->look.pad;
		int bh = badge->look.height + 2 * badge->look.pad;
		if (width > 0 && height > 0 &&
		    !(badge->x < x + width && x < badge->x + bw && badge->y < y + height && y < badge->y + bh))
			continue;
		cairo_t *cr = cairo_create(badge->surface);
		cairo_set_operator(cr, CAIRO_OPERATOR_CLEAR);
		cairo_paint(cr);
		cairo_destroy(cr);
		cairo_surface_flush(badge->surface);
		badge->blanked = 1;
	}
	XSync(overlay->display, False);
	*composited = neru_x11_overlay_composited(overlay);

	return saved;
}

void neru_x11_overlay_unblank(NeruX11Overlay *overlay, cairo_surface_t *saved) {
	if (overlay == NULL || saved == NULL) {
		return;
	}

	// Separate context, since overlay->cr has the HiDPI scale and the copy is
	// in device pixels.
	cairo_t *cr = cairo_create(overlay->surface);
	cairo_set_operator(cr, CAIRO_OPERATOR_SOURCE);
	cairo_set_source_surface(cr, saved, 0, 0);
	cairo_paint(cr);
	cairo_destroy(cr);
	cairo_surface_flush(overlay->surface);
	for (int b = 0; b < NERU_BADGE_SLOTS; b++) {
		NeruX11Badge *badge = &overlay->badges[b];
		if (!badge->blanked)
			continue;
		neru_x11_badge_paint(badge);
		badge->blanked = 0;
	}
	XFlush(overlay->display);
	cairo_surface_destroy(saved);
}

void neru_x11_overlay_clear(NeruX11Overlay *overlay) {
	cairo_save(overlay->cr);
	cairo_set_operator(overlay->cr, CAIRO_OPERATOR_CLEAR);
	cairo_paint(overlay->cr);
	cairo_restore(overlay->cr);
	cairo_surface_flush(overlay->surface);
	XClearWindow(overlay->display, overlay->window);
	XFlush(overlay->display);
}

void neru_x11_overlay_clear_buffered(NeruX11Overlay *overlay) {
	cairo_save(overlay->cr);
	cairo_set_operator(overlay->cr, CAIRO_OPERATOR_CLEAR);
	cairo_paint(overlay->cr);
	cairo_restore(overlay->cr);
}

void neru_x11_overlay_clear_rect(NeruX11Overlay *overlay, int x, int y, int width, int height) {
	if (overlay == NULL || width <= 0 || height <= 0) {
		return;
	}

	cairo_save(overlay->cr);
	cairo_set_operator(overlay->cr, CAIRO_OPERATOR_CLEAR);
	cairo_rectangle(overlay->cr, x, y, width, height);
	cairo_fill(overlay->cr);
	cairo_restore(overlay->cr);
	cairo_surface_flush(overlay->surface);
	XClearArea(overlay->display, overlay->window, x, y, (unsigned int)width, (unsigned int)height, False);
	XFlush(overlay->display);
}

void neru_x11_overlay_resize(NeruX11Overlay *overlay) {
	// Ask the server. DisplayWidth/DisplayHeight read Xlib's cached root size,
	// which only XRRUpdateConfiguration refreshes, and nothing reads RandR
	// events here, so a monitor added later would sit outside the overlay.
	Window root;
	int x, y;
	unsigned int root_width, root_height, border, depth;
	if (!XGetGeometry(overlay->display, overlay->root, &root, &x, &y, &root_width, &root_height, &border, &depth)) {
		return;
	}
	int width = (int)root_width;
	int height = (int)root_height;
	if (width == overlay->width && height == overlay->height) {
		return;
	}
	overlay->width = width;
	overlay->height = height;
	XResizeWindow(overlay->display, overlay->window, width, neru_x11_overlay_window_height(height));
	cairo_xlib_surface_set_size(overlay->surface, width, neru_x11_overlay_window_height(height));
	XFlush(overlay->display);
}

static void neru_x11_overlay_color(cairo_t *cr, unsigned int color) {
	double a = ((color >> 24) & 0xFF) / 255.0;
	double r = ((color >> 16) & 0xFF) / 255.0;
	double g = ((color >> 8) & 0xFF) / 255.0;
	double b = (color & 0xFF) / 255.0;
	cairo_set_source_rgba(cr, r, g, b, a);
}

void neru_x11_overlay_rect(
    NeruX11Overlay *overlay, double x, double y, double width, double height, unsigned int fill, unsigned int stroke,
    double stroke_width) {
	cairo_t *cr = overlay->cr;
	cairo_save(cr);
	cairo_rectangle(cr, x, y, width, height);
	neru_x11_overlay_color(cr, fill);
	cairo_fill_preserve(cr);
	neru_x11_overlay_color(cr, stroke);
	cairo_set_line_width(cr, stroke_width);
	cairo_stroke(cr);
	cairo_restore(cr);
}

static void neru_x11_overlay_rounded_path(cairo_t *cr, double x, double y, double width, double height, double radius) {
	double max_radius = (width < height ? width : height) / 2.0;
	if (radius > max_radius)
		radius = max_radius;
	if (radius <= 0) {
		cairo_rectangle(cr, x, y, width, height);
		return;
	}

	const double deg = 0.0174532925199432957692;
	cairo_new_sub_path(cr);
	cairo_arc(cr, x + width - radius, y + radius, radius, -90.0 * deg, 0.0 * deg);
	cairo_arc(cr, x + width - radius, y + height - radius, radius, 0.0 * deg, 90.0 * deg);
	cairo_arc(cr, x + radius, y + height - radius, radius, 90.0 * deg, 180.0 * deg);
	cairo_arc(cr, x + radius, y + radius, radius, 180.0 * deg, 270.0 * deg);
	cairo_close_path(cr);
}

void neru_x11_overlay_rounded_rect(
    NeruX11Overlay *overlay, double x, double y, double width, double height, double radius, unsigned int fill,
    unsigned int stroke, double stroke_width, double opacity) {
	cairo_t *cr = overlay->cr;
	cairo_save(cr);
	// Below full opacity fill and stroke fade as one layer, so the fill does
	// not show through the stroke. The clip keeps the group to the shape.
	int faded = opacity < 1.0;
	if (faded) {
		double pad = stroke_width / 2.0 + 1.0;
		cairo_rectangle(cr, x - pad, y - pad, width + 2.0 * pad, height + 2.0 * pad);
		cairo_clip(cr);
		cairo_push_group(cr);
	}
	neru_x11_overlay_rounded_path(cr, x, y, width, height, radius);
	neru_x11_overlay_color(cr, fill);
	cairo_fill_preserve(cr);
	neru_x11_overlay_color(cr, stroke);
	cairo_set_line_width(cr, stroke_width);
	cairo_stroke(cr);
	if (faded) {
		cairo_pop_group_to_source(cr);
		cairo_paint_with_alpha(cr, opacity);
	}
	cairo_restore(cr);
}

// Builds a rounded rectangle with an optional triangular tail merged into one
// edge, as one closed outline. edge 0 is no tail, 1 a tail on top (apex
// above), 2 on the bottom (apex below). The tail base (a_left..a_right) is
// clamped to the edge's flat span and dropped if nothing is left. One path
// means one fill and stroke, with no seam from a separate translucent triangle.
static void neru_x11_hint_badge_path(
    cairo_t *cr, double x, double y, double w, double h, double radius, int edge, double a_left, double a_right,
    double tip_x, double tip_y) {
	double r = radius;
	double max_r = (w < h ? w : h) / 2.0;
	if (r > max_r)
		r = max_r;
	if (r < 0)
		r = 0;

	double flat_left = x + r;
	double flat_right = x + w - r;
	if (edge != 0) {
		if (a_left < flat_left)
			a_left = flat_left;
		if (a_right > flat_right)
			a_right = flat_right;
		if (a_left >= a_right)
			edge = 0;
	}

	const double deg = 0.0174532925199432957692;
	cairo_new_sub_path(cr);
	cairo_move_to(cr, flat_left, y);
	if (edge == 1) {
		cairo_line_to(cr, a_left, y);
		cairo_line_to(cr, tip_x, tip_y);
		cairo_line_to(cr, a_right, y);
	}
	cairo_line_to(cr, flat_right, y);
	if (r > 0)
		cairo_arc(cr, x + w - r, y + r, r, -90.0 * deg, 0.0 * deg);
	cairo_line_to(cr, x + w, y + h - r);
	if (r > 0)
		cairo_arc(cr, x + w - r, y + h - r, r, 0.0 * deg, 90.0 * deg);
	if (edge == 2) {
		cairo_line_to(cr, a_right, y + h);
		cairo_line_to(cr, tip_x, tip_y);
		cairo_line_to(cr, a_left, y + h);
	}
	cairo_line_to(cr, flat_left, y + h);
	if (r > 0)
		cairo_arc(cr, x + r, y + h - r, r, 90.0 * deg, 180.0 * deg);
	cairo_line_to(cr, x, y + r);
	if (r > 0)
		cairo_arc(cr, x + r, y + r, r, 180.0 * deg, 270.0 * deg);
	cairo_close_path(cr);
}

// Fills and strokes a hint badge and optional tail as one outline (see
// neru_x11_hint_badge_path).
void neru_x11_overlay_hint_badge(
    NeruX11Overlay *overlay, double x, double y, double width, double height, double radius, int edge, double a_left,
    double a_right, double tip_x, double tip_y, unsigned int fill, unsigned int stroke, double stroke_width) {
	cairo_t *cr = overlay->cr;
	cairo_save(cr);
	neru_x11_hint_badge_path(cr, x, y, width, height, radius, edge, a_left, a_right, tip_x, tip_y);
	neru_x11_overlay_color(cr, fill);
	cairo_fill_preserve(cr);
	neru_x11_overlay_color(cr, stroke);
	cairo_set_line_width(cr, stroke_width);
	cairo_stroke(cr);
	cairo_restore(cr);
}

void neru_x11_overlay_text(
    NeruX11Overlay *overlay, const char *text, const char *matched, const char *font_family, double x, double y,
    double font_size, unsigned int color, unsigned int matched_color, int bold) {
	cairo_t *cr = overlay->cr;
	cairo_text_extents_t extents;
	char family[256];
	neru_font_family_to_draw(font_family, text, family, sizeof(family));
	cairo_save(cr);
	cairo_select_font_face(
	    cr, family, CAIRO_FONT_SLANT_NORMAL, bold ? CAIRO_FONT_WEIGHT_BOLD : CAIRO_FONT_WEIGHT_NORMAL);
	cairo_set_font_size(cr, font_size);
	cairo_text_extents(cr, text, &extents);
	cairo_move_to(cr, x - (extents.width / 2.0) - extents.x_bearing, y - (extents.height / 2.0) - extents.y_bearing);
	// cairo_show_text advances the current point, so the rest follows the prefix.
	size_t matched_len = strlen(matched);
	if (matched_len > 0) {
		neru_x11_overlay_color(cr, matched_color);
		cairo_show_text(cr, matched);
	}
	neru_x11_overlay_color(cr, color);
	cairo_show_text(cr, text + matched_len);
	cairo_restore(cr);
}

void neru_x11_overlay_flush(NeruX11Overlay *overlay) {
	cairo_surface_flush(overlay->surface);
	XFlush(overlay->display);
}

// neru_x11_display_scale for the overlay's display. Positions are already
// device pixels. Callers scale font sizes and stroke widths by it for HiDPI.
double neru_x11_overlay_scale(NeruX11Overlay *overlay) {
	if (overlay == NULL) {
		return 1.0;
	}

	return neru_x11_display_scale(overlay->display);
}

static int neru_x11_badge_create(NeruX11Overlay *overlay, NeruX11Badge *badge, int x, int y, int width, int height) {
	XSetWindowAttributes attrs;
	attrs.override_redirect = True;
	attrs.colormap = overlay->colormap;
	attrs.background_pixel = 0;
	attrs.border_pixel = 0;
	attrs.event_mask = NoEventMask;
	badge->window = XCreateWindow(
	    overlay->display, overlay->root, x, y, (unsigned int)width, (unsigned int)height, 0, 32, InputOutput,
	    overlay->visual, CWOverrideRedirect | CWColormap | CWBackPixel | CWBorderPixel | CWEventMask, &attrs);
	if (badge->window == 0)
		return 0;

	// Same identity and window type as the overlay, so compositor rules for
	// it (no shadows, say) cover badges too.
	XClassHint class_hint = {.res_name = "neru-overlay", .res_class = "neru-overlay"};
	XSetClassHint(overlay->display, badge->window, &class_hint);
	XStoreName(overlay->display, badge->window, "neru-overlay");
	Atom dock = XInternAtom(overlay->display, "_NET_WM_WINDOW_TYPE_DOCK", False);
	Atom window_type = XInternAtom(overlay->display, "_NET_WM_WINDOW_TYPE", False);
	XChangeProperty(
	    overlay->display, badge->window, window_type, XA_ATOM, 32, PropModeReplace, (unsigned char *)&dock, 1);
	Atom state = XInternAtom(overlay->display, "_NET_WM_STATE", False);
	Atom above = XInternAtom(overlay->display, "_NET_WM_STATE_ABOVE", False);
	XChangeProperty(overlay->display, badge->window, state, XA_ATOM, 32, PropModeReplace, (unsigned char *)&above, 1);

	XserverRegion region = XFixesCreateRegion(overlay->display, NULL, 0);
	XFixesSetWindowShapeRegion(overlay->display, badge->window, ShapeInput, 0, 0, region);
	XFixesDestroyRegion(overlay->display, region);

	badge->surface = cairo_xlib_surface_create(overlay->display, badge->window, overlay->visual, width, height);
	badge->x = x;
	badge->y = y;
	return 1;
}

int neru_x11_overlay_badge(NeruX11Overlay *overlay, int slot, int x, int y, const NeruBadgeLook *look) {
	if (overlay == NULL || slot < 0 || slot >= NERU_BADGE_SLOTS)
		return 0;
	NeruX11Badge *badge = &overlay->badges[slot];
	if (!overlay->mapped) {
		neru_x11_overlay_hide_badge(overlay, slot);
		return 0;
	}

	int width = look->width + 2 * look->pad;
	int height = look->height + 2 * look->pad;
	if (badge->window == 0 && !neru_x11_badge_create(overlay, badge, x, y, width, height))
		return 0;

	// Compare against what was asked, so an unchanged badge resolves no font.
	int resized = !badge->painted || look->width != badge->look.width || look->height != badge->look.height ||
	              look->pad != badge->look.pad;
	int repaint = !badge->painted || !neru_badge_look_equal(look, &badge->asked);
	int moved = x != badge->x || y != badge->y;
	if (!repaint && !moved && badge->visible)
		return 1;

	if (repaint) {
		badge->asked = *look;
		badge->look = *look;
		neru_font_family_to_draw(look->family, look->text, badge->look.family, sizeof(badge->look.family));
	}

	if (resized) {
		XMoveResizeWindow(overlay->display, badge->window, x, y, (unsigned int)width, (unsigned int)height);
		cairo_xlib_surface_set_size(badge->surface, width, height);
	} else if (moved) {
		XMoveWindow(overlay->display, badge->window, x, y);
	}
	badge->x = x;
	badge->y = y;

	int was_visible = badge->visible;
	if (!was_visible)
		XMapRaised(overlay->display, badge->window);
	badge->visible = 1;
	badge->blanked = 0;

	// A window loses its pixels on unmap or resize, so repaint for those.
	if (repaint || resized || !was_visible) {
		neru_x11_badge_paint(badge);
		badge->painted = 1;
	}
	XFlush(overlay->display);
	return 1;
}

void neru_x11_overlay_hide_badge(NeruX11Overlay *overlay, int slot) {
	if (overlay == NULL || slot < 0 || slot >= NERU_BADGE_SLOTS)
		return;
	NeruX11Badge *badge = &overlay->badges[slot];
	badge->blanked = 0;
	if (!badge->visible)
		return;
	XUnmapWindow(overlay->display, badge->window);
	XFlush(overlay->display);
	badge->visible = 0;
}
