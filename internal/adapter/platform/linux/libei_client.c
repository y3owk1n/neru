#include "libei_client.h"

#include <libei.h>
#include <liboeffis.h>
#include <poll.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <unistd.h>

struct NeruEiClient {
	struct oeffis *oeffis;
	struct ei *ei;

	struct ei_seat *seat;  // seat kept for the two stage bind
	int seat_caps_bound;   // keyboard bound, pointer still pending

	struct ei_device *pointer;
	int pointer_resumed;
	int pointer_emulating;

	struct ei_device *keyboard;
	int keyboard_resumed;
	int keyboard_emulating;

	uint32_t seq;

	// Depressed modifiers from the compositor's last report, and a running
	// count of bits its reports turned on.
	uint32_t mods_depressed;
	uint32_t mods_risen;
};

static int64_t now_ms(void) {
	struct timespec ts;
	clock_gettime(CLOCK_MONOTONIC, &ts);
	return (int64_t)ts.tv_sec * 1000 + ts.tv_nsec / 1000000;
}

// Blocks until fd is readable or the deadline passes. Returns 1 when readable,
// 0 on timeout, -1 on error.
static int wait_readable(int fd, int64_t deadline_ms) {
	int64_t remaining = deadline_ms - now_ms();
	if (remaining < 0) {
		remaining = 0;
	}

	struct pollfd pfd = {.fd = fd, .events = POLLIN};
	int rc = poll(&pfd, 1, (int)remaining);
	if (rc > 0) {
		return 1;
	}
	if (rc == 0) {
		return 0;
	}
	return -1;
}

// Processes queued libei events: seat, pointer and keyboard devices, and their
// pause and resume.
static void drain(NeruEiClient *c) {
	struct ei_event *e;
	while ((e = ei_get_event(c->ei)) != NULL) {
		switch (ei_event_get_type(e)) {
		case EI_EVENT_SEAT_ADDED: {
			struct ei_seat *s = ei_event_get_seat(e);
			if (!c->seat) {
				c->seat = ei_seat_ref(s);
				// Stage 1 of the two stage bind, keyboard alone. See
				// attach_eis.
				ei_seat_bind_capabilities(s, EI_DEVICE_CAP_KEYBOARD, NULL);
			}
			break;
		}
		case EI_EVENT_DEVICE_ADDED: {
			struct ei_device *d = ei_event_get_device(e);
			if (!c->pointer && ei_device_has_capability(d, EI_DEVICE_CAP_POINTER_ABSOLUTE)) {
				c->pointer = ei_device_ref(d);
			}
			if (!c->keyboard && ei_device_has_capability(d, EI_DEVICE_CAP_KEYBOARD)) {
				c->keyboard = ei_device_ref(d);
			}
			break;
		}
		case EI_EVENT_DEVICE_RESUMED: {
			struct ei_device *d = ei_event_get_device(e);
			if (d == c->pointer) {
				c->pointer_resumed = 1;
				c->pointer_emulating = 0;
			}
			if (d == c->keyboard) {
				c->keyboard_resumed = 1;
				c->keyboard_emulating = 0;
			}
			break;
		}
		case EI_EVENT_DEVICE_PAUSED: {
			struct ei_device *d = ei_event_get_device(e);
			if (d == c->pointer) {
				c->pointer_resumed = 0;
				c->pointer_emulating = 0;
			}
			if (d == c->keyboard) {
				c->keyboard_resumed = 0;
				c->keyboard_emulating = 0;
			}
			break;
		}
		case EI_EVENT_KEYBOARD_MODIFIERS: {
			uint32_t mods = ei_event_keyboard_get_xkb_mods_depressed(e);
			c->mods_risen += (uint32_t)__builtin_popcount(mods & ~c->mods_depressed);
			c->mods_depressed = mods;
			break;
		}
		case EI_EVENT_DEVICE_REMOVED: {
			struct ei_device *d = ei_event_get_device(e);
			if (d == c->pointer) {
				ei_device_unref(c->pointer);
				c->pointer = NULL;
				c->pointer_resumed = 0;
				c->pointer_emulating = 0;
			}
			if (d == c->keyboard) {
				ei_device_unref(c->keyboard);
				c->keyboard = NULL;
				c->keyboard_resumed = 0;
				c->keyboard_emulating = 0;
			}
			break;
		}
		default:
			break;
		}
		ei_event_unref(e);
	}
}

// Dispatches pending socket data and drains the events. Non-blocking, safe
// before every emit.
static void pump(NeruEiClient *c) {
	int fd = ei_get_fd(c->ei);
	struct pollfd pfd = {.fd = fd, .events = POLLIN};
	if (poll(&pfd, 1, 0) > 0) {
		ei_dispatch(c->ei);
	}
	drain(c);
}

// Starts an emulation transaction on a resumed device. Returns 1 when the
// device is ready for events.
static int ensure_emulating(NeruEiClient *c, struct ei_device *device, int resumed, int *emulating) {
	if (!device || !resumed) {
		return 0;
	}
	if (!*emulating) {
		ei_device_start_emulating(device, ++c->seq);
		*emulating = 1;
	}
	return 1;
}

// Attaches a libei sender to an open EIS socket and pumps until the devices
// are usable. Returns 1 when ready to emit.
//
// owns_fd says whether to close eis_fd if libei never takes it. 0 for
// liboeffis, where oeffis_unref closes it, 1 for ConnectToEIS. Once
// ei_setup_backend_fd runs, libei closes it at ei_unref.
static int attach_eis(NeruEiClient *c, int eis_fd, int owns_fd, int64_t deadline) {
	// 1) Sender context on the EIS fd.
	c->ei = ei_new_sender(NULL);
	if (!c->ei) {
		if (owns_fd) {
			close(eis_fd);
		}
		return 0;
	}
	ei_configure_name(c->ei, "neru");
	if (ei_setup_backend_fd(c->ei, eis_fd) != 0) {
		return 0;
	}

	// 2) Pump until the absolute pointer resumes.
	int efd = ei_get_fd(c->ei);
	while (!c->pointer_resumed) {
		if (wait_readable(efd, deadline) != 1) {
			return 0;
		}
		ei_dispatch(c->ei);
		drain(c);

		// Two stage bind. KWin drops the keyboard when keyboard and pointer
		// are bound in one ei_seat_bind_capabilities() call
		// (https://bugs.kde.org/show_bug.cgi?id=520464). Stage 1 in drain
		// binds the keyboard alone, stage 2 here binds the pointer after it.
		if (c->seat && !c->seat_caps_bound) {
			ei_dispatch(c->ei);
			// Drain stage 1 events first so c->keyboard and
			// c->keyboard_resumed are current.
			drain(c);
			ei_seat_bind_capabilities(
			    c->seat, EI_DEVICE_CAP_KEYBOARD, EI_DEVICE_CAP_POINTER, EI_DEVICE_CAP_POINTER_ABSOLUTE,
			    EI_DEVICE_CAP_BUTTON, EI_DEVICE_CAP_SCROLL, NULL);
			c->seat_caps_bound = 1;
		}
	}

	// 3) Give the keyboard a short extra window, since its events can trail
	// the pointer's. Without a keyboard grant this times out in ~1 s and the
	// pointer still works. See neru_ei_has_keyboard.
	{
		int64_t kbd_deadline = now_ms() + 1000;
		while (!c->keyboard_resumed && now_ms() < kbd_deadline) {
			if (wait_readable(efd, kbd_deadline) != 1) {
				break;
			}
			ei_dispatch(c->ei);
			drain(c);
		}
	}

	return 1;
}

NeruEiClient *neru_ei_connect(int timeout_ms) {
	NeruEiClient *c = calloc(1, sizeof(*c));
	if (!c) {
		return NULL;
	}

	int64_t deadline = now_ms() + (timeout_ms > 0 ? timeout_ms : 30000);

	// liboeffis portal session. Prompts on every start (see the header).
	c->oeffis = oeffis_new(NULL);
	if (!c->oeffis) {
		neru_ei_disconnect(c);
		return NULL;
	}
	oeffis_create_session(c->oeffis, OEFFIS_DEVICE_POINTER | OEFFIS_DEVICE_KEYBOARD);

	int eis_fd = -1;
	int ofd = oeffis_get_fd(c->oeffis);
	while (eis_fd < 0) {
		if (wait_readable(ofd, deadline) != 1) {
			neru_ei_disconnect(c);
			return NULL;
		}
		oeffis_dispatch(c->oeffis);
		enum oeffis_event_type ev = oeffis_get_event(c->oeffis);
		if (ev == OEFFIS_EVENT_CONNECTED_TO_EIS) {
			eis_fd = oeffis_get_eis_fd(c->oeffis);
		} else if (ev == OEFFIS_EVENT_DISCONNECTED || ev == OEFFIS_EVENT_CLOSED) {
			neru_ei_disconnect(c);
			return NULL;
		}
	}

	// owns_fd = 0: struct oeffis owns the descriptor until libei takes it.
	if (!attach_eis(c, eis_fd, 0, deadline)) {
		neru_ei_disconnect(c);
		return NULL;
	}

	return c;
}

NeruEiClient *neru_ei_connect_fd(int eis_fd, int timeout_ms) {
	if (eis_fd < 0) {
		return NULL;
	}

	NeruEiClient *c = calloc(1, sizeof(*c));
	if (!c) {
		close(eis_fd);
		return NULL;
	}

	int64_t deadline = now_ms() + (timeout_ms > 0 ? timeout_ms : 30000);

	// owns_fd = 1: the caller handed the descriptor over.
	if (!attach_eis(c, eis_fd, 1, deadline)) {
		neru_ei_disconnect(c);
		return NULL;
	}

	return c;
}

void neru_ei_disconnect(NeruEiClient *c) {
	if (!c) {
		return;
	}
	if (c->pointer) {
		if (c->pointer_emulating) {
			ei_device_stop_emulating(c->pointer);
		}
		ei_device_unref(c->pointer);
	}
	if (c->keyboard) {
		if (c->keyboard_emulating) {
			ei_device_stop_emulating(c->keyboard);
		}
		ei_device_unref(c->keyboard);
	}
	if (c->seat) {
		ei_seat_unref(c->seat);
	}
	if (c->ei) {
		ei_unref(c->ei);
	}
	if (c->oeffis) {
		oeffis_unref(c->oeffis);
	}
	free(c);
}

int neru_ei_move_abs(NeruEiClient *c, int x, int y) {
	if (!c) {
		return 0;
	}
	pump(c);
	if (!ensure_emulating(c, c->pointer, c->pointer_resumed, &c->pointer_emulating)) {
		return 0;
	}
	ei_device_pointer_motion_absolute(c->pointer, (double)x, (double)y);
	ei_device_frame(c->pointer, ei_now(c->ei));

	// Zero delta relative motion so KWin repaints the cursor at the warped
	// spot. Absolute motion alone moves the logical pointer but the visible
	// cursor can lag on KWin.
	if (ei_device_has_capability(c->pointer, EI_DEVICE_CAP_POINTER)) {
		ei_device_pointer_motion(c->pointer, 0.0, 0.0);
		ei_device_frame(c->pointer, ei_now(c->ei));
	}

	ei_dispatch(c->ei);
	return 1;
}

int neru_ei_button(NeruEiClient *c, int button, int pressed) {
	if (!c) {
		return 0;
	}
	pump(c);
	if (!ensure_emulating(c, c->pointer, c->pointer_resumed, &c->pointer_emulating)) {
		return 0;
	}
	ei_device_button_button(c->pointer, (uint32_t)button, pressed != 0);
	ei_device_frame(c->pointer, ei_now(c->ei));
	ei_dispatch(c->ei);
	return 1;
}

int neru_ei_scroll(NeruEiClient *c, int axis, double delta) {
	if (!c) {
		return 0;
	}
	pump(c);
	if (!ensure_emulating(c, c->pointer, c->pointer_resumed, &c->pointer_emulating)) {
		return 0;
	}
	if (axis == 1) {
		ei_device_scroll_delta(c->pointer, delta, 0.0);
	} else {
		ei_device_scroll_delta(c->pointer, 0.0, delta);
	}
	ei_device_frame(c->pointer, ei_now(c->ei));
	ei_dispatch(c->ei);
	return 1;
}

int neru_ei_scroll_discrete(NeruEiClient *c, int axis, int value120) {
	if (!c) {
		return 0;
	}
	pump(c);
	if (!ensure_emulating(c, c->pointer, c->pointer_resumed, &c->pointer_emulating)) {
		return 0;
	}
	if (axis == 1) {
		ei_device_scroll_discrete(c->pointer, value120, 0);
	} else {
		ei_device_scroll_discrete(c->pointer, 0, value120);
	}
	ei_device_frame(c->pointer, ei_now(c->ei));
	ei_dispatch(c->ei);
	return 1;
}

int neru_ei_key(NeruEiClient *c, int keycode, int pressed) {
	if (!c) {
		return 0;
	}
	pump(c);
	if (!ensure_emulating(c, c->keyboard, c->keyboard_resumed, &c->keyboard_emulating)) {
		return 0;
	}
	ei_device_keyboard_key(c->keyboard, (uint32_t)keycode, pressed != 0);
	ei_device_frame(c->keyboard, ei_now(c->ei));
	ei_dispatch(c->ei);
	return 1;
}

uint32_t neru_ei_modifiers_risen(NeruEiClient *c) {
	if (!c) {
		return 0;
	}
	pump(c);
	return c->mods_risen;
}

int neru_ei_has_keyboard(NeruEiClient *c) {
	if (!c) {
		return 0;
	}
	// The keyboard can show up after connect stops waiting (it waits only for
	// the pointer), so pump first.
	pump(c);
	// Check existence only. A brief compositor pause would otherwise read as a
	// permanent "not granted".
	return c->keyboard != NULL;
}
