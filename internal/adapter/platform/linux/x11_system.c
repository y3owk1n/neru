#include "x11_system.h"

#include "x11_error_trap.h"

#include <X11/Xatom.h>
#include <X11/Xlib.h>
#include <X11/Xresource.h>
#include <X11/Xutil.h>
#include <X11/extensions/XTest.h>
#include <X11/extensions/Xrandr.h>
#include <errno.h>
#include <fcntl.h>
#include <poll.h>
#include <pthread.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <unistd.h>

Display *neru_x11_open_display(void) { return XOpenDisplay(NULL); }

double neru_x11_display_scale(Display *display) {
	if (display == NULL) {
		return 1.0;
	}

	double scale = 1.0;
	char *resource_string = XResourceManagerString(display);
	if (resource_string != NULL) {
		XrmInitialize();
		XrmDatabase db = XrmGetStringDatabase(resource_string);
		if (db != NULL) {
			char *type = NULL;
			XrmValue value;
			if (XrmGetResource(db, "Xft.dpi", "Xft.Dpi", &type, &value) && value.addr != NULL) {
				double dpi = atof(value.addr);
				if (dpi > 0.0) {
					scale = dpi / 96.0;
				}
			}
			XrmDestroyDatabase(db);
		}
	}

	if (scale < 1.0) {
		scale = 1.0;
	}
	if (scale > 4.0) {
		scale = 4.0;
	}
	return scale;
}

void neru_x11_close_display(Display *display) {
	if (display != NULL) {
		XCloseDisplay(display);
	}
}

static Window neru_x11_root_window(Display *display) { return RootWindow(display, DefaultScreen(display)); }

int neru_x11_query_pointer(Display *display, int *x, int *y) {
	Window root = neru_x11_root_window(display);
	Window root_return;
	Window child_return;
	int win_x, win_y;
	unsigned int mask_return;

	return XQueryPointer(display, root, &root_return, &child_return, x, y, &win_x, &win_y, &mask_return);
}

// Xwayland only sees the pointer over an X window, so XQueryPointer returns a
// stale position or the screen centre. neru_x11_discover_pointer maps a
// transparent override redirect window over the whole root, and the pointer's
// entry gives the real position. The window takes no focus and is unmapped
// before returning.
// NERU_X11_POINTER_SETTLE_MS is how long to wait after the entry for the
// motion with the fresh position.
#define NERU_X11_POINTER_SETTLE_MS 40

int neru_x11_discover_pointer(Display *display, int timeout_ms, int *x, int *y) {
	int screen = DefaultScreen(display);
	Window root = neru_x11_root_window(display);

	// InputOutput because Xwayland gives a surface only to drawable windows,
	// and the compositor sends the pointer only into surfaces. A 32-bit visual
	// with no background keeps it transparent.
	XVisualInfo visual_info;
	if (!XMatchVisualInfo(display, screen, 32, TrueColor, &visual_info)) {
		return 0;
	}

	// Trap creation and map only, so the wait doesn't hold the global trap
	// lock. An allocation failure must fail the sync without exiting.
	XSetWindowAttributes attrs;
	attrs.override_redirect = True;
	attrs.event_mask = EnterWindowMask | PointerMotionMask;
	attrs.background_pixel = 0;
	attrs.border_pixel = 0;
	neru_x11_error_trap_begin(display);
	attrs.colormap = XCreateColormap(display, root, visual_info.visual, AllocNone);
	Window probe = XCreateWindow(
	    display, root, 0, 0, (unsigned int)DisplayWidth(display, screen), (unsigned int)DisplayHeight(display, screen),
	    0, visual_info.depth, InputOutput, visual_info.visual,
	    CWOverrideRedirect | CWEventMask | CWColormap | CWBackPixel | CWBorderPixel, &attrs);
	XMapRaised(display, probe);
	if (neru_x11_error_trap_end(display)) {
		neru_x11_error_trap_begin(display);
		XDestroyWindow(display, probe);
		XFreeColormap(display, attrs.colormap);
		neru_x11_error_trap_end(display);
		return 0;
	}

	// The entry may have Xwayland's stale position. The motion right after it
	// has the fresh one. Wait briefly for it.
	int found = 0;
	int settled = 0;
	int fd = ConnectionNumber(display);
	struct timespec start;
	clock_gettime(CLOCK_MONOTONIC, &start);
	long entered_at_ms = -1;
	for (;;) {
		while (XPending(display) > 0) {
			XEvent event;
			XNextEvent(display, &event);
			if (event.type == MotionNotify && event.xmotion.window == probe) {
				*x = event.xmotion.x_root;
				*y = event.xmotion.y_root;
				found = 1;
				settled = 1;
			} else if (event.type == EnterNotify && event.xcrossing.window == probe && !found) {
				*x = event.xcrossing.x_root;
				*y = event.xcrossing.y_root;
				found = 1;
			}
		}
		if (settled) {
			break;
		}
		struct timespec now;
		clock_gettime(CLOCK_MONOTONIC, &now);
		long elapsed_ms = (now.tv_sec - start.tv_sec) * 1000L + (now.tv_nsec - start.tv_nsec) / 1000000L;
		if (found && entered_at_ms < 0) {
			entered_at_ms = elapsed_ms;
		}
		if (elapsed_ms >= timeout_ms || (found && elapsed_ms - entered_at_ms >= NERU_X11_POINTER_SETTLE_MS)) {
			break;
		}
		long remaining_ms = timeout_ms - elapsed_ms;
		if (found && entered_at_ms + NERU_X11_POINTER_SETTLE_MS - elapsed_ms < remaining_ms) {
			remaining_ms = entered_at_ms + NERU_X11_POINTER_SETTLE_MS - elapsed_ms;
		}
		struct pollfd pfd = {fd, POLLIN, 0};
		poll(&pfd, 1, (int)remaining_ms);
	}

	XDestroyWindow(display, probe);
	XFreeColormap(display, attrs.colormap);
	XFlush(display);
	return found;
}

int neru_x11_move_pointer(Display *display, int x, int y) {
	int ok = XTestFakeMotionEvent(display, -1, x, y, CurrentTime);
	XFlush(display);
	return ok;
}

// neru_x11_root_has_live_wm reports whether a live EWMH window manager runs on
// this display, via the _NET_SUPPORTING_WM_CHECK handshake. The root points to
// a window the WM created, and that window points back to itself.
//
// Needed because an absent _NET_ACTIVE_WINDOW can also mean nothing is focused
// (Openbox in CI sets none until something takes focus). _NET_SUPPORTED can't
// tell, since root properties outlive a killed WM. The check window dies with
// the WM's connection.
static int neru_x11_root_has_live_wm(Display *display) {
	Atom property = XInternAtom(display, "_NET_SUPPORTING_WM_CHECK", False);
	Atom actual_type;
	int actual_format;
	unsigned long item_count;
	unsigned long bytes_after;
	unsigned char *data = NULL;
	Window root = neru_x11_root_window(display);
	int status = XGetWindowProperty(
	    display, root, property, 0, 1, False, XA_WINDOW, &actual_type, &actual_format, &item_count, &bytes_after,
	    &data);

	if (status != Success || actual_type != XA_WINDOW || actual_format != 32 || item_count == 0 || data == NULL) {
		if (data != NULL) {
			XFree(data);
		}

		return 0;
	}

	Window wm_window = *((Window *)data);
	XFree(data);

	if (wm_window == None) {
		return 0;
	}

	// A stale property points to a destroyed window, so this read can fail with
	// BadWindow. Must be trapped or Xlib's default handler exits the daemon.
	data = NULL;

	neru_x11_error_trap_begin(display);
	status = XGetWindowProperty(
	    display, wm_window, property, 0, 1, False, XA_WINDOW, &actual_type, &actual_format, &item_count, &bytes_after,
	    &data);
	int trapped = neru_x11_error_trap_end(display);

	if (trapped || status != Success || actual_type != XA_WINDOW || actual_format != 32 || item_count == 0 ||
	    data == NULL) {
		if (data != NULL) {
			XFree(data);
		}

		return 0;
	}

	Window echoed = *((Window *)data);
	XFree(data);

	// The self-reference catches window id reuse. A reused id returns the
	// other client's property, which won't match.
	return echoed == wm_window;
}

int neru_x11_get_active_window(Display *display, Window *out) {
	Atom property = XInternAtom(display, "_NET_ACTIVE_WINDOW", False);
	Atom actual_type;
	int actual_format;
	unsigned long item_count;
	unsigned long bytes_after;
	unsigned char *data = NULL;
	Window root = neru_x11_root_window(display);
	int status = XGetWindowProperty(
	    display, root, property, 0, 1, False, XA_WINDOW, &actual_type, &actual_format, &item_count, &bytes_after,
	    &data);

	if (status != Success) {
		if (data != NULL) {
			XFree(data);
		}
		return NERU_X11_ACTIVE_WINDOW_QUERY_FAILED;
	}

	// Absent is Success with type None, with no WM or with nothing focused.
	// The handshake decides which.
	if (actual_type == None) {
		if (data != NULL) {
			XFree(data);
		}
		return neru_x11_root_has_live_wm(display) ? NERU_X11_ACTIVE_WINDOW_NONE : NERU_X11_ACTIVE_WINDOW_NO_WM;
	}

	// A type or format mismatch is also Success with nothing fetched. Anything
	// but one 32-bit WINDOW is malformed.
	if (actual_type != XA_WINDOW || actual_format != 32 || item_count == 0 || data == NULL) {
		if (data != NULL) {
			XFree(data);
		}
		return NERU_X11_ACTIVE_WINDOW_MALFORMED;
	}

	Window active = *((Window *)data);
	XFree(data);

	if (active == None) {
		return NERU_X11_ACTIVE_WINDOW_NONE;  // A live desktop with nothing focused.
	}

	*out = active;

	return NERU_X11_ACTIVE_WINDOW_OK;
}

// The requests below target windows owned by other clients, and
// _NET_ACTIVE_WINDOW can name one already gone. BadWindow would make Xlib's
// default handler call exit(), so each runs inside the shared trap. The pid
// query reports a gone window as its own result. The others return nothing.

int neru_x11_get_window_pid(Display *display, Window window, unsigned long *out) {
	if (window == 0) {
		// Same as a window that died.
		return NERU_X11_WINDOW_PID_WINDOW_GONE;
	}

	Atom property = XInternAtom(display, "_NET_WM_PID", False);
	Atom actual_type;
	int actual_format;
	unsigned long item_count;
	unsigned long bytes_after;
	unsigned char *data = NULL;

	neru_x11_error_trap_begin(display);
	int status = XGetWindowProperty(
	    display, window, property, 0, 1, False, XA_CARDINAL, &actual_type, &actual_format, &item_count, &bytes_after,
	    &data);
	int trapped = neru_x11_error_trap_end(display);

	// Classify, then free once. A trapped call may still have allocated.
	int result;

	if (trapped) {
		// BadWindow. The window closed since it was read.
		result = NERU_X11_WINDOW_PID_WINDOW_GONE;
	} else if (status != Success) {
		result = NERU_X11_WINDOW_PID_QUERY_FAILED;
	} else if (actual_type == None) {
		// Absent is Success with type None. EWMH lets a live window omit
		// its pid.
		result = NERU_X11_WINDOW_PID_ABSENT;
	} else if (actual_type != XA_CARDINAL || actual_format != 32 || item_count == 0 || data == NULL) {
		// A type or format mismatch is also Success with nothing fetched.
		// Anything but a 32-bit CARDINAL is malformed, and reading a narrower
		// format as unsigned long would overrun the property.
		result = NERU_X11_WINDOW_PID_MALFORMED;
	} else {
		*out = *((unsigned long *)data);
		result = NERU_X11_WINDOW_PID_OK;
	}

	if (data != NULL) {
		XFree(data);
	}

	return result;
}

char *neru_x11_get_window_class(Display *display, Window window) {
	if (window == 0) {
		return NULL;
	}

	XClassHint hint = {NULL, NULL};

	neru_x11_error_trap_begin(display);
	int got = XGetClassHint(display, window, &hint);
	int trapped = neru_x11_error_trap_end(display);

	if (got == 0 || trapped) {
		// A trapped call may still have filled the hint, so free it.
		if (hint.res_name != NULL) {
			XFree(hint.res_name);
		}
		if (hint.res_class != NULL) {
			XFree(hint.res_class);
		}

		return NULL;
	}

	char *class_name = NULL;
	if (hint.res_class != NULL) {
		class_name = strdup(hint.res_class);
	}

	if (hint.res_name != NULL) {
		XFree(hint.res_name);
	}
	if (hint.res_class != NULL) {
		XFree(hint.res_class);
	}

	return class_name;
}

// Titles past this many 32-bit units (16 KiB) are truncated. AT-SPI frame
// names are far shorter.
#define NERU_X11_TITLE_MAX_LONGS 4096

char *neru_x11_get_window_title(Display *display, Window window) {
	if (window == 0) {
		return NULL;
	}

	Atom property = XInternAtom(display, "_NET_WM_NAME", False);
	Atom utf8 = XInternAtom(display, "UTF8_STRING", False);
	Atom actual_type;
	int actual_format;
	unsigned long item_count;
	unsigned long bytes_after;
	unsigned char *data = NULL;

	neru_x11_error_trap_begin(display);
	int status = XGetWindowProperty(
	    display, window, property, 0, NERU_X11_TITLE_MAX_LONGS, False, utf8, &actual_type, &actual_format, &item_count,
	    &bytes_after, &data);
	int trapped = neru_x11_error_trap_end(display);

	if (trapped) {
		// BadWindow. The window closed after the active window read.
		if (data != NULL) {
			XFree(data);
		}
		return NULL;
	}

	char *title = NULL;
	if (status == Success && actual_type == utf8 && actual_format == 8 && item_count > 0 && data != NULL) {
		// item_count is the byte length for an 8-bit property.
		title = strndup((const char *)data, item_count);
	}
	if (data != NULL) {
		XFree(data);
	}
	if (title != NULL) {
		return title;
	}

	// Older toolkits set only ICCCM WM_NAME (Latin-1 or COMPOUND_TEXT).
	// XFetchName returns the raw bytes, which AT-SPI reports too.
	char *wm_name = NULL;
	neru_x11_error_trap_begin(display);
	int got = XFetchName(display, window, &wm_name);
	trapped = neru_x11_error_trap_end(display);

	if (got != 0 && !trapped && wm_name != NULL && wm_name[0] != '\0') {
		title = strdup(wm_name);
	}
	if (wm_name != NULL) {
		XFree(wm_name);
	}

	return title;
}

NeruX11Monitor *neru_x11_get_monitors(Display *display, int *count) {
	Window root = neru_x11_root_window(display);
	int monitor_count = 0;
	XRRMonitorInfo *monitors = XRRGetMonitors(display, root, True, &monitor_count);
	if (monitors == NULL || monitor_count <= 0) {
		*count = 0;
		return NULL;
	}

	NeruX11Monitor *result = calloc((size_t)monitor_count, sizeof(NeruX11Monitor));
	if (result == NULL) {
		XRRFreeMonitors(monitors);
		*count = 0;
		return NULL;
	}

	for (int i = 0; i < monitor_count; i++) {
		result[i].x = monitors[i].x;
		result[i].y = monitors[i].y;
		result[i].width = monitors[i].width;
		result[i].height = monitors[i].height;
		result[i].primary = monitors[i].primary;
		if (monitors[i].name != None) {
			char *atom_name = XGetAtomName(display, monitors[i].name);
			if (atom_name != NULL) {
				result[i].name = strdup(atom_name);
				XFree(atom_name);
			}
		}
	}

	XRRFreeMonitors(monitors);
	*count = monitor_count;

	return result;
}

int neru_x11_get_window_bounds(Display *display, Window window, int *x, int *y, int *w, int *h) {
	if (window == 0) {
		return 0;
	}

	// attrs.x/y are relative to the parent, so translate to root coordinates.
	// One trapped section for both, since the window can die between them.
	XWindowAttributes attrs;
	int root_x = 0;
	int root_y = 0;
	Window child;

	neru_x11_error_trap_begin(display);
	int got_attrs = XGetWindowAttributes(display, window, &attrs);
	int translated =
	    got_attrs != 0 ? XTranslateCoordinates(display, window, attrs.root, 0, 0, &root_x, &root_y, &child) : 0;
	int trapped = neru_x11_error_trap_end(display);

	if (got_attrs == 0 || translated == 0 || trapped) {
		return 0;
	}

	*x = root_x;
	*y = root_y;
	*w = attrs.width;
	*h = attrs.height;

	return 1;
}

void neru_x11_free_monitors(NeruX11Monitor *monitors, int count) {
	if (monitors == NULL) {
		return;
	}

	for (int i = 0; i < count; i++) {
		free(monitors[i].name);
	}

	free(monitors);
}

// Focused-window monitor

struct NeruX11FocusMonitor {
	Display *display;
	Window root;
	Atom active_atom;
	int event_pipe[2];  // [0] read (exposed to Go), [1] write (thread)
	int quit_pipe[2];   // [0] read (thread), [1] write (stop)
	pthread_t thread;
	int thread_started;
};

static void neru_x11_set_nonblock_cloexec(int fd) {
	if (fd < 0) {
		return;
	}

	int flags = fcntl(fd, F_GETFL, 0);
	if (flags != -1) {
		fcntl(fd, F_SETFL, flags | O_NONBLOCK);
	}

	int fdflags = fcntl(fd, F_GETFD, 0);
	if (fdflags != -1) {
		fcntl(fd, F_SETFD, fdflags | FD_CLOEXEC);
	}
}

static void neru_x11_close_pipe(int pipe_fds[2]) {
	if (pipe_fds[0] >= 0) {
		close(pipe_fds[0]);
		pipe_fds[0] = -1;
	}
	if (pipe_fds[1] >= 0) {
		close(pipe_fds[1]);
		pipe_fds[1] = -1;
	}
}

// Polls the X11 connection and the quit pipe. Only this thread uses its
// display, so no XInitThreads. A _NET_ACTIVE_WINDOW PropertyNotify writes one
// byte to the event pipe per burst, and Go queries the active window again.
static void *neru_x11_focus_loop(void *arg) {
	NeruX11FocusMonitor *m = (NeruX11FocusMonitor *)arg;
	int xfd = ConnectionNumber(m->display);

	struct pollfd fds[2];
	fds[0].fd = xfd;
	fds[0].events = POLLIN;
	fds[1].fd = m->quit_pipe[0];
	fds[1].events = POLLIN;

	int connection_lost = 0;

	for (;;) {
		fds[0].revents = 0;
		fds[1].revents = 0;

		int pr = poll(fds, 2, -1);
		if (pr < 0) {
			if (errno == EINTR) {
				continue;
			}
			connection_lost = 1;
			break;
		}

		if (fds[1].revents & POLLIN) {
			break;  // stop() signaled a clean exit, and stop() closes the pipes.
		}

		if (fds[0].revents & (POLLERR | POLLHUP | POLLNVAL)) {
			connection_lost = 1;
			break;  // X connection died.
		}

		if (!(fds[0].revents & POLLIN)) {
			continue;
		}

		int changed = 0;
		while (XPending(m->display) > 0) {
			XEvent ev;
			XNextEvent(m->display, &ev);
			if (ev.type == PropertyNotify && ev.xproperty.window == m->root && ev.xproperty.atom == m->active_atom) {
				changed = 1;
			}
		}

		if (changed) {
			char b = 1;
			ssize_t n = write(m->event_pipe[1], &b, 1);
			(void)n;  // Best effort. EAGAIN means a prior byte is unread.
		}
	}

	// On a dead X connection, close the write end so Go sees POLLHUP and falls
	// back to polling. -1 stops a later stop() closing a reused fd. Only this
	// thread writes the pipe, so no lock.
	if (connection_lost && m->event_pipe[1] >= 0) {
		close(m->event_pipe[1]);
		m->event_pipe[1] = -1;
	}

	return NULL;
}

NeruX11FocusMonitor *neru_x11_focus_monitor_start(void) {
	if (getenv("DISPLAY") == NULL) {
		return NULL;
	}

	Display *display = XOpenDisplay(NULL);
	if (display == NULL) {
		return NULL;
	}

	NeruX11FocusMonitor *m = calloc(1, sizeof(NeruX11FocusMonitor));
	if (m == NULL) {
		XCloseDisplay(display);
		return NULL;
	}

	m->display = display;
	m->root = neru_x11_root_window(display);
	m->active_atom = XInternAtom(display, "_NET_ACTIVE_WINDOW", False);
	m->event_pipe[0] = -1;
	m->event_pipe[1] = -1;
	m->quit_pipe[0] = -1;
	m->quit_pipe[1] = -1;

	if (pipe(m->event_pipe) != 0 || pipe(m->quit_pipe) != 0) {
		neru_x11_close_pipe(m->event_pipe);
		neru_x11_close_pipe(m->quit_pipe);
		XCloseDisplay(display);
		free(m);
		return NULL;
	}

	neru_x11_set_nonblock_cloexec(m->event_pipe[0]);
	neru_x11_set_nonblock_cloexec(m->event_pipe[1]);
	neru_x11_set_nonblock_cloexec(m->quit_pipe[0]);
	neru_x11_set_nonblock_cloexec(m->quit_pipe[1]);

	XSelectInput(display, m->root, PropertyChangeMask);
	XFlush(display);

	if (pthread_create(&m->thread, NULL, neru_x11_focus_loop, m) != 0) {
		neru_x11_close_pipe(m->event_pipe);
		neru_x11_close_pipe(m->quit_pipe);
		XCloseDisplay(display);
		free(m);
		return NULL;
	}
	m->thread_started = 1;

	return m;
}

int neru_x11_focus_monitor_fd(NeruX11FocusMonitor *monitor) {
	if (monitor == NULL) {
		return -1;
	}
	return monitor->event_pipe[0];
}

void neru_x11_focus_monitor_stop(NeruX11FocusMonitor *monitor) {
	if (monitor == NULL) {
		return;
	}

	if (monitor->thread_started) {
		char b = 1;
		ssize_t n = write(monitor->quit_pipe[1], &b, 1);
		(void)n;
		pthread_join(monitor->thread, NULL);
		monitor->thread_started = 0;
	}

	neru_x11_close_pipe(monitor->event_pipe);
	neru_x11_close_pipe(monitor->quit_pipe);

	if (monitor->display != NULL) {
		XCloseDisplay(monitor->display);
		monitor->display = NULL;
	}

	free(monitor);
}

// Screen-configuration monitor (RandR)

struct NeruX11ScreenMonitor {
	Display *display;
	Window root;
	int randr_event_base;
	int event_pipe[2];  // [0] read (exposed to Go), [1] write (thread)
	int quit_pipe[2];   // [0] read (thread), [1] write (stop)
	pthread_t thread;
	int thread_started;
};

// Like the focus loop. On RRScreenChangeNotify it refreshes this connection's
// cached configuration and signals the pipe, and Go lists monitors again.
static void *neru_x11_screen_loop(void *arg) {
	NeruX11ScreenMonitor *m = (NeruX11ScreenMonitor *)arg;
	int xfd = ConnectionNumber(m->display);

	struct pollfd fds[2];
	fds[0].fd = xfd;
	fds[0].events = POLLIN;
	fds[1].fd = m->quit_pipe[0];
	fds[1].events = POLLIN;

	int connection_lost = 0;

	for (;;) {
		fds[0].revents = 0;
		fds[1].revents = 0;

		int pr = poll(fds, 2, -1);
		if (pr < 0) {
			if (errno == EINTR) {
				continue;
			}
			connection_lost = 1;
			break;
		}

		if (fds[1].revents & POLLIN) {
			break;  // stop() signaled a clean exit, and stop() closes the pipes.
		}

		if (fds[0].revents & (POLLERR | POLLHUP | POLLNVAL)) {
			connection_lost = 1;
			break;  // X connection died.
		}

		if (!(fds[0].revents & POLLIN)) {
			continue;
		}

		int changed = 0;
		while (XPending(m->display) > 0) {
			XEvent ev;
			XNextEvent(m->display, &ev);
			// Refreshes the cached size on this connection only. Others keep
			// returning the old DisplayWidth.
			XRRUpdateConfiguration(&ev);
			if (ev.type == m->randr_event_base + RRScreenChangeNotify) {
				changed = 1;
			}
		}

		if (changed) {
			char b = 1;
			ssize_t n = write(m->event_pipe[1], &b, 1);
			(void)n;  // Best effort. EAGAIN means a prior byte is unread.
		}
	}

	// As in the focus loop, a dead connection closes the write end.
	if (connection_lost && m->event_pipe[1] >= 0) {
		close(m->event_pipe[1]);
		m->event_pipe[1] = -1;
	}

	return NULL;
}

NeruX11ScreenMonitor *neru_x11_screen_monitor_start(void) {
	if (getenv("DISPLAY") == NULL) {
		return NULL;
	}

	Display *display = XOpenDisplay(NULL);
	if (display == NULL) {
		return NULL;
	}

	int event_base = 0;
	int error_base = 0;
	if (XRRQueryExtension(display, &event_base, &error_base) == 0) {
		XCloseDisplay(display);
		return NULL;  // No RandR, no screen change events.
	}

	NeruX11ScreenMonitor *m = calloc(1, sizeof(NeruX11ScreenMonitor));
	if (m == NULL) {
		XCloseDisplay(display);
		return NULL;
	}

	m->display = display;
	m->root = neru_x11_root_window(display);
	m->randr_event_base = event_base;
	m->event_pipe[0] = -1;
	m->event_pipe[1] = -1;
	m->quit_pipe[0] = -1;
	m->quit_pipe[1] = -1;

	if (pipe(m->event_pipe) != 0 || pipe(m->quit_pipe) != 0) {
		neru_x11_close_pipe(m->event_pipe);
		neru_x11_close_pipe(m->quit_pipe);
		XCloseDisplay(display);
		free(m);
		return NULL;
	}

	neru_x11_set_nonblock_cloexec(m->event_pipe[0]);
	neru_x11_set_nonblock_cloexec(m->event_pipe[1]);
	neru_x11_set_nonblock_cloexec(m->quit_pipe[0]);
	neru_x11_set_nonblock_cloexec(m->quit_pipe[1]);

	XRRSelectInput(display, m->root, RRScreenChangeNotifyMask);
	XFlush(display);

	if (pthread_create(&m->thread, NULL, neru_x11_screen_loop, m) != 0) {
		neru_x11_close_pipe(m->event_pipe);
		neru_x11_close_pipe(m->quit_pipe);
		XCloseDisplay(display);
		free(m);
		return NULL;
	}
	m->thread_started = 1;

	return m;
}

int neru_x11_screen_monitor_fd(NeruX11ScreenMonitor *monitor) {
	if (monitor == NULL) {
		return -1;
	}
	return monitor->event_pipe[0];
}

void neru_x11_screen_monitor_stop(NeruX11ScreenMonitor *monitor) {
	if (monitor == NULL) {
		return;
	}

	if (monitor->thread_started) {
		char b = 1;
		ssize_t n = write(monitor->quit_pipe[1], &b, 1);
		(void)n;
		pthread_join(monitor->thread, NULL);
		monitor->thread_started = 0;
	}

	neru_x11_close_pipe(monitor->event_pipe);
	neru_x11_close_pipe(monitor->quit_pipe);

	if (monitor->display != NULL) {
		XCloseDisplay(monitor->display);
		monitor->display = NULL;
	}

	free(monitor);
}
