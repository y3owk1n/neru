#ifndef OVERLAY_WAYLAND_H
#define OVERLAY_WAYLAND_H

#include "badge_paint.h"
#include "common_defs.h"

#include <cairo/cairo.h>
#include <stddef.h>
#include <wayland-client.h>
#include <xkbcommon/xkbcommon.h>

#define NERU_KEY_RING_CAP 32
#define NERU_NUM_BUFFERS 3

typedef struct {
	uint32_t registry_name;  // wl_registry global id, for matching on output removal
	int x, y, width, height;
	int scale;  // integer wl_output.scale, used without fractional scale
	// Preferred scale over 120 (180 is 1.5x) from wp_fractional_scale_v1. 0
	// until received, and `scale` applies meanwhile.
	int fractional_scale_120;
	struct wl_output *wl_output;
	struct zxdg_output_v1 *xdg_output;
	struct wp_viewport *viewport;                     // scales the over-rendered buffer to logical size
	struct wp_fractional_scale_v1 *fractional_scale;  // per surface preferred scale

	struct wl_surface *wl_surface;
	struct zwlr_layer_surface_v1 *layer_surface;

	// The active buffer. Aliases one pool slot below.
	// neru_wayland_overlay_select_buffer repoints it, so draw and commit code
	// read one set of fields.
	struct wl_buffer *buffer;
	cairo_surface_t *cairo_surface;
	cairo_t *cr;
	void *shm_data;
	size_t shm_size;

	// Double buffered pool
	struct wl_buffer *buffers[NERU_NUM_BUFFERS];
	cairo_surface_t *cairo_surfaces[NERU_NUM_BUFFERS];
	cairo_t *crs[NERU_NUM_BUFFERS];
	void *shm_datas[NERU_NUM_BUFFERS];
	size_t shm_sizes[NERU_NUM_BUFFERS];
	int busy[NERU_NUM_BUFFERS];
	int num_buffers;
	int current_buffer;
} NeruWaylandOverlayScreen;

// One shared memory buffer of a badge. Each badge has two, so it can paint a
// change while the compositor holds the one on screen.
typedef struct {
	struct wl_buffer *buffer;
	void *data;
	size_t size;
	int width, height;  // in buffer pixels
	int busy;
} NeruWaylandBadgeBuffer;

// Indicator badge on a wl_subsurface of one output's overlay surface. Its own
// surface means moving or hiding it leaves the overlay's drawing alone, and a
// subsurface stays above the overlay on every compositor, which a second layer
// surface doesn't. Destroyed with its parent, rebuilt on the next draw.
typedef struct {
	struct wl_surface *surface;
	struct wl_subsurface *subsurface;
	struct wp_viewport *viewport;
	struct wl_surface *parent;  // the overlay surface it was made on
	int screen;                 // index of that overlay surface's output

	NeruWaylandBadgeBuffer buffers[2];
	int current;  // buffer the badge shows, -1 for none

	NeruBadgeLook look;   // what the current buffer holds, family resolved
	NeruBadgeLook asked;  // what the caller asked for
	int x, y;             // global logical position of the surface corner
	int visible;
	int blanked;  // taken off for a capture, to restore after
} NeruWaylandBadge;

typedef struct {
	char keys[NERU_KEY_RING_CAP][256];
	char texts[NERU_KEY_RING_CAP][16];  // typed character, "" for none
	int head;
	int tail;
	int count;
	int last;  // slot neru_wayland_overlay_get_key returned last
} NeruWaylandKeyRing;

typedef struct {
	struct wl_display *display;
	struct wl_registry *registry;
	struct wl_compositor *compositor;
	struct wl_subcompositor *subcompositor;  // NULL when the compositor lacks it, then no badges
	struct wl_shm *shm;
	struct zxdg_output_manager_v1 *xdg_output_mgr;
	struct zwlr_layer_shell_v1 *layer_shell;
	struct wp_viewporter *viewporter;                       // NULL when compositor lacks wp_viewporter
	struct wp_fractional_scale_manager_v1 *fractional_mgr;  // NULL when compositor lacks fractional scale
	struct wl_seat *wl_seat;
	struct wl_keyboard *wl_keyboard;

	struct xkb_context *xkb_ctx;
	struct xkb_state *xkb_state;
	struct xkb_state *name_state;  // xkb_state without Shift, for key names

	NeruWaylandOverlayScreen screens[NERU_MAX_OUTPUTS];
	int nr_screens;

	// Set once neru_wayland_overlay_new wires xdg_output for the initial
	// outputs. After that a hotplugged wl_output wires its xdg_output in the
	// registry handler.
	int outputs_configured;

	int configured;
	int keyboard_interactivity_set;

	// Our surface holding keyboard focus, NULL when none does. A leave sets
	// focus_lost and the next poll clears it.
	struct wl_surface *keyboard_focus;
	int focus_lost;

	int event_fd;
	int running;

	NeruWaylandKeyRing key_ring;

	NeruWaylandBadge badges[NERU_BADGE_SLOTS];
} NeruWaylandOverlay;

NeruWaylandOverlay *neru_wayland_overlay_new(void);
void neru_wayland_overlay_destroy(NeruWaylandOverlay *overlay);
void neru_wayland_overlay_setup_buffers(NeruWaylandOverlay *overlay);
void neru_wayland_overlay_show(NeruWaylandOverlay *overlay);
void neru_wayland_overlay_hide(NeruWaylandOverlay *overlay);
void neru_wayland_overlay_set_keyboard_capture(NeruWaylandOverlay *overlay, int enabled);
void neru_wayland_overlay_clear(NeruWaylandOverlay *overlay);
void neru_wayland_overlay_clear_rect(NeruWaylandOverlay *overlay, double x, double y, double width, double height);
void neru_wayland_overlay_flush(NeruWaylandOverlay *overlay);
void neru_wayland_overlay_sync(NeruWaylandOverlay *overlay);
void neru_wayland_overlay_select_buffer(NeruWaylandOverlay *overlay, int index);
int neru_wayland_overlay_available_buffer(NeruWaylandOverlay *overlay);
void neru_wayland_overlay_dispatch_pending(NeruWaylandOverlay *overlay);

// Nothing on screen to clear, and every spare buffer held by the compositor.
#define NERU_BLANK_NOTHING_SHOWN (-1)
#define NERU_BLANK_NO_BUFFER (-2)

// Commits a cleared spare buffer over the one on screen and waits up to
// timeout_ms for a frame without it. The surface stays mapped, so the overlay
// keeps the keyboard. Returns the untouched on screen buffer's index for
// neru_wayland_overlay_unblank, or a NERU_BLANK_ code. A positive width and
// height clear only that rectangle, in global coordinates.
int neru_wayland_overlay_blank(
    NeruWaylandOverlay *overlay, int timeout_ms, double x, double y, double width, double height);
void neru_wayland_overlay_unblank(NeruWaylandOverlay *overlay, int saved);
void neru_wayland_overlay_rect(
    NeruWaylandOverlay *overlay, double x, double y, double width, double height, unsigned int fill,
    unsigned int stroke, double stroke_width);
void neru_wayland_overlay_rounded_rect(
    NeruWaylandOverlay *overlay, double x, double y, double width, double height, double radius, unsigned int fill,
    unsigned int stroke, double stroke_width, double opacity);
void neru_wayland_overlay_hint_badge(
    NeruWaylandOverlay *overlay, double x, double y, double width, double height, double radius, int edge,
    double a_left, double a_right, double tip_x, double tip_y, unsigned int fill, unsigned int stroke,
    double stroke_width);
// Draws text centered on x, y. Its leading bytes matched, a prefix of text,
// draw in matched_color.
void neru_wayland_overlay_text(
    NeruWaylandOverlay *overlay, const char *text, const char *matched, const char *font_family, double x, double y,
    double font_size, unsigned int color, unsigned int matched_color, int bold);
// Badge draw results. Skipped means no overlay surface to attach to or no
// released buffer. The badge stays hidden and the next draw retries.
#define NERU_BADGE_DRAWN 1
#define NERU_BADGE_SKIPPED 0
#define NERU_BADGE_UNSUPPORTED (-1)

// Shows look in badge slot with its top left at global logical (x, y), on the
// output holding the badge center. Paints only when look changed, commits
// nothing when neither look nor position did.
int neru_wayland_overlay_badge(NeruWaylandOverlay *overlay, int slot, int x, int y, const NeruBadgeLook *look);
// Takes badge slot off the screen.
void neru_wayland_overlay_hide_badge(NeruWaylandOverlay *overlay, int slot);
int neru_wayland_overlay_poll(NeruWaylandOverlay *overlay);
const char *neru_wayland_overlay_get_key(NeruWaylandOverlay *overlay);
// The typed character of the key neru_wayland_overlay_get_key last returned,
// "" for none.
const char *neru_wayland_overlay_last_key_text(NeruWaylandOverlay *overlay);

#endif /* OVERLAY_WAYLAND_H */
