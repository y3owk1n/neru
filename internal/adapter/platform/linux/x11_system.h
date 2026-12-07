#ifndef X11_SYSTEM_H
#define X11_SYSTEM_H

#include <X11/Xlib.h>
#include <X11/Xutil.h>

typedef struct {
	int x;
	int y;
	int width;
	int height;
	int primary;
	char *name;
} NeruX11Monitor;

// Results of reading _NET_ACTIVE_WINDOW. Nothing focused is a valid result.
// The failures stay separate because each has a different fix.
typedef enum {
	NERU_X11_ACTIVE_WINDOW_OK = 0,            // *out holds a live window id
	NERU_X11_ACTIVE_WINDOW_NONE = 1,          // queried fine, nothing is focused
	NERU_X11_ACTIVE_WINDOW_NO_WM = 2,         // no live EWMH window manager owns this display
	NERU_X11_ACTIVE_WINDOW_QUERY_FAILED = 3,  // XGetWindowProperty failed
	NERU_X11_ACTIVE_WINDOW_MALFORMED = 4,     // present but not a 32-bit WINDOW
} NeruX11ActiveWindowResult;

// Results of reading _NET_WM_PID. No pid is a valid result, since older and
// remote clients omit it. A window that closed is a failure.
typedef enum {
	NERU_X11_WINDOW_PID_OK = 0,            // *out holds the window's pid
	NERU_X11_WINDOW_PID_ABSENT = 1,        // read fine, the window sets no _NET_WM_PID
	NERU_X11_WINDOW_PID_WINDOW_GONE = 2,   // request errored, the window has closed
	NERU_X11_WINDOW_PID_QUERY_FAILED = 3,  // XGetWindowProperty failed
	NERU_X11_WINDOW_PID_MALFORMED = 4,     // present but not a 32-bit CARDINAL
} NeruX11WindowPIDResult;

Display *neru_x11_open_display(void);
// neru_x11_display_scale returns the desktop UI scale, Xft.dpi / 96 clamped to
// [1.0, 4.0], or 1.0 when Xft.dpi is unset. X11 has no per monitor scale, so
// this one factor applies everywhere.
double neru_x11_display_scale(Display *display);
void neru_x11_close_display(Display *display);
int neru_x11_query_pointer(Display *display, int *x, int *y);
int neru_x11_discover_pointer(Display *display, int timeout_ms, int *x, int *y);
int neru_x11_move_pointer(Display *display, int x, int y);
// neru_x11_get_active_window reads _NET_ACTIVE_WINDOW from the root window.
// Returns a NeruX11ActiveWindowResult and writes *out only on OK.
int neru_x11_get_active_window(Display *display, Window *out);
// neru_x11_get_window_pid reads _NET_WM_PID off window. Returns a
// NeruX11WindowPIDResult and writes *out only on OK.
int neru_x11_get_window_pid(Display *display, Window window, unsigned long *out);
// neru_x11_get_window_class returns a copy of WM_CLASS res_class, or NULL.
// Caller must free() it.
char *neru_x11_get_window_class(Display *display, Window window);
// neru_x11_get_window_title returns a copy of _NET_WM_NAME, falling back to
// WM_NAME, or NULL when neither is set or the window closed. Caller must
// free() it.
char *neru_x11_get_window_title(Display *display, Window window);
NeruX11Monitor *neru_x11_get_monitors(Display *display, int *count);
void neru_x11_free_monitors(NeruX11Monitor *monitors, int count);

// neru_x11_get_window_bounds fills window's bounds in root coordinates.
// Returns 1 on success, 0 when the window closed or the server refused. Use
// neru_x11_get_active_window to tell nothing focused from failure.
int neru_x11_get_window_bounds(Display *display, Window window, int *x, int *y, int *w, int *h);

// NeruX11FocusMonitor watches _NET_ACTIVE_WINDOW on a dedicated X11
// connection and thread, and signals a self-pipe on each change. Opaque to Go.
typedef struct NeruX11FocusMonitor NeruX11FocusMonitor;

// neru_x11_focus_monitor_start starts the monitor thread. Returns NULL when X11
// is unavailable. Caller releases it with neru_x11_focus_monitor_stop.
NeruX11FocusMonitor *neru_x11_focus_monitor_start(void);

// neru_x11_focus_monitor_fd returns an fd that turns readable when the active
// window changes, or -1. Owned by the monitor, don't close it.
int neru_x11_focus_monitor_fd(NeruX11FocusMonitor *monitor);

// neru_x11_focus_monitor_stop signals the thread to exit, joins it, and frees
// the monitor. Safe to call with NULL.
void neru_x11_focus_monitor_stop(NeruX11FocusMonitor *monitor);

// NeruX11ScreenMonitor is NeruX11FocusMonitor for RandR screen changes
// (monitors added, removed, resized or moved).
typedef struct NeruX11ScreenMonitor NeruX11ScreenMonitor;

// neru_x11_screen_monitor_start starts the monitor thread. Returns NULL when
// X11 or RandR is unavailable. Caller releases it with
// neru_x11_screen_monitor_stop.
NeruX11ScreenMonitor *neru_x11_screen_monitor_start(void);

// neru_x11_screen_monitor_fd returns an fd that turns readable on screen
// changes, or -1. Owned by the monitor, don't close it.
int neru_x11_screen_monitor_fd(NeruX11ScreenMonitor *monitor);

// neru_x11_screen_monitor_stop signals the thread to exit, joins it, and frees
// the monitor. Safe to call with NULL.
void neru_x11_screen_monitor_stop(NeruX11ScreenMonitor *monitor);

#endif /* X11_SYSTEM_H */
