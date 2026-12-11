#include "wayland_keymap.h"

#include <poll.h>
#include <stdlib.h>
#include <string.h>
#include <strings.h>
#include <sys/mman.h>
#include <unistd.h>
#include <wayland-client.h>
#include <xkbcommon/xkbcommon.h>

struct keymap_ready {
	struct xkb_state *state;
	// Names keys for Neru's bindings. Shares state's keymap but is never fed
	// a key. Each lookup copies the live modifiers in and locks the layout to
	// reference_layout, so a language switch can't move a binding.
	struct xkb_state *command_state;
	xkb_layout_index_t reference_layout;
	// Layout name the user forced, or NULL for automatic. requested_found
	// says whether this keymap has it.
	char *requested_layout;
	int requested_found;
	int ready;
	// Set when a keymap arrives after neru_xkb_state_create returns.
	// neru_xkb_state_dispatch reports and clears it.
	int changed;
};

struct neru_xkb_state {
	struct xkb_state *state;
	struct wl_display *display;
	struct wl_seat *wl_seat;
	struct wl_keyboard *wl_keyboard;
	struct keymap_ready kr;  // listener data, lives as long as this struct
};

// Reference layout

// Top letter row, AD01 to AD10. Its symbols tell a Latin layout from others.
static const char *const letter_row[] = {"AD01", "AD02", "AD03", "AD04", "AD05",
                                         "AD06", "AD07", "AD08", "AD09", "AD10"};

// Reports whether every letter row key types printable ASCII at the base level
// of layout. Dvorak passes (' , . then Latin), Russian and Greek fail. Locks
// commands to the layout under test, so commands is scratch here.
static int layout_is_ascii(struct xkb_state *commands, xkb_layout_index_t layout) {
	struct xkb_keymap *keymap = xkb_state_get_keymap(commands);
	xkb_state_update_mask(commands, 0, 0, 0, 0, 0, layout);

	for (size_t i = 0; i < sizeof(letter_row) / sizeof(letter_row[0]); i++) {
		xkb_keycode_t key = xkb_keymap_key_by_name(keymap, letter_row[i]);
		if (key == XKB_KEYCODE_INVALID)
			return 0;

		xkb_keysym_t keysym = xkb_state_key_get_one_sym(commands, key);
		if (keysym <= 0x20 || keysym >= 0x7f)
			return 0;
	}

	return 1;
}

// The first ASCII capable layout, or XKB_LAYOUT_INVALID. Ignores the active
// layout, since mutter, KWin, wlroots and Hyprland send wl_keyboard.modifiers
// (which has the group) only to the focused client, and Neru never has
// keyboard focus.
static xkb_layout_index_t reference_layout(struct xkb_state *commands) {
	xkb_layout_index_t layouts = xkb_keymap_num_layouts(xkb_state_get_keymap(commands));
	for (xkb_layout_index_t layout = 0; layout < layouts; layout++) {
		if (layout_is_ascii(commands, layout))
			return layout;
	}

	return XKB_LAYOUT_INVALID;
}

// Index of the layout whose XKB name matches name (case insensitive), or
// XKB_LAYOUT_INVALID.
static xkb_layout_index_t layout_by_name(struct xkb_keymap *keymap, const char *name) {
	xkb_layout_index_t layouts = xkb_keymap_num_layouts(keymap);
	for (xkb_layout_index_t layout = 0; layout < layouts; layout++) {
		const char *candidate = xkb_keymap_layout_get_name(keymap, layout);
		if (candidate && strcasecmp(candidate, name) == 0)
			return layout;
	}

	return XKB_LAYOUT_INVALID;
}

// Sets the reference layout for the current keymap: the forced one when the
// keymap has it, else the automatic choice.
static void choose_reference(struct keymap_ready *kr) {
	kr->reference_layout = reference_layout(kr->command_state);
	kr->requested_found = 1;
	if (!kr->requested_layout)
		return;

	xkb_layout_index_t forced = layout_by_name(xkb_state_get_keymap(kr->command_state), kr->requested_layout);
	if (forced == XKB_LAYOUT_INVALID) {
		kr->requested_found = 0;
		return;
	}

	kr->reference_layout = forced;
}

// Compiles a keymap and rebuilds both states from it. A later keymap means the
// compositor changed layouts or options. GNOME renumbers layouts when a switch
// crosses one of its groups of four, so the reference is picked again for
// every keymap.
static void keymap_ready_load(struct keymap_ready *kr, const char *map_str) {
	struct xkb_context *ctx = xkb_context_new(XKB_CONTEXT_NO_FLAGS);
	if (!ctx)
		return;

	struct xkb_keymap *keymap =
	    xkb_keymap_new_from_string(ctx, map_str, XKB_KEYMAP_FORMAT_TEXT_V1, XKB_KEYMAP_COMPILE_NO_FLAGS);
	xkb_context_unref(ctx);
	if (!keymap)
		return;

	struct xkb_state *fresh = xkb_state_new(keymap);
	struct xkb_state *commands = xkb_state_new(keymap);
	xkb_keymap_unref(keymap);
	if (!fresh || !commands) {
		if (fresh)
			xkb_state_unref(fresh);
		if (commands)
			xkb_state_unref(commands);
		return;
	}

	if (kr->state) {
		xkb_state_unref(kr->state);
		xkb_state_unref(kr->command_state);
	}
	kr->changed = 1;
	kr->state = fresh;
	kr->command_state = commands;
	choose_reference(kr);
}

// wl_keyboard listener (only .keymap is used)

static void neru_keyboard_keymap(
    void *data, struct wl_keyboard *wl_keyboard, uint32_t format, int32_t fd, uint32_t size) {
	struct keymap_ready *kr = data;
	if (format == WL_KEYBOARD_KEYMAP_FORMAT_XKB_V1) {
		char *map_str = mmap(NULL, size, PROT_READ, MAP_PRIVATE, fd, 0);
		if (map_str != MAP_FAILED) {
			keymap_ready_load(kr, map_str);
			munmap(map_str, size);
		}
	}
	close(fd);
	kr->ready = 1;
}

static void neru_keyboard_enter(
    void *data, struct wl_keyboard *wl_keyboard, uint32_t serial, struct wl_surface *surface, struct wl_array *keys) {}

static void neru_keyboard_leave(
    void *data, struct wl_keyboard *wl_keyboard, uint32_t serial, struct wl_surface *surface) {}

static void neru_keyboard_key(
    void *data, struct wl_keyboard *wl_keyboard, uint32_t serial, uint32_t time, uint32_t key, uint32_t state) {}

static void neru_keyboard_modifiers(
    void *data, struct wl_keyboard *wl_keyboard, uint32_t serial, uint32_t mods_depressed, uint32_t mods_latched,
    uint32_t mods_locked, uint32_t group) {
	struct keymap_ready *kr = data;
	if (kr->state) {
		xkb_state_update_mask(kr->state, mods_depressed, mods_latched, mods_locked, 0, 0, group);
	}
}

static void neru_keyboard_repeat_info(void *data, struct wl_keyboard *wl_keyboard, int32_t rate, int32_t delay) {}

static const struct wl_keyboard_listener keyboard_listener = {
    .keymap = neru_keyboard_keymap,
    .enter = neru_keyboard_enter,
    .leave = neru_keyboard_leave,
    .key = neru_keyboard_key,
    .modifiers = neru_keyboard_modifiers,
    .repeat_info = neru_keyboard_repeat_info,
};

// wl_seat listener

// Asks for a keyboard only when the seat reports one, since asking a seat
// without one is a protocol error that drops the connection. The event is
// level triggered, so losing the keyboard resends it with the bit clear. The
// dead keyboard is released then and a new one requested when it returns.
static void neru_seat_capabilities(void *data, struct wl_seat *seat, uint32_t capabilities) {
	neru_xkb_state *state = data;
	int has_keyboard = (capabilities & WL_SEAT_CAPABILITY_KEYBOARD) != 0;
	if (has_keyboard && !state->wl_keyboard) {
		state->wl_keyboard = wl_seat_get_keyboard(seat);
		wl_keyboard_add_listener(state->wl_keyboard, &keyboard_listener, &state->kr);
	} else if (!has_keyboard && state->wl_keyboard) {
		if (wl_keyboard_get_version(state->wl_keyboard) >= WL_KEYBOARD_RELEASE_SINCE_VERSION)
			wl_keyboard_release(state->wl_keyboard);
		else
			wl_keyboard_destroy(state->wl_keyboard);
		state->wl_keyboard = NULL;
	}
}

static void neru_seat_name(void *data, struct wl_seat *seat, const char *name) {}

static const struct wl_seat_listener seat_listener = {
    .capabilities = neru_seat_capabilities,
    .name = neru_seat_name,
};

// wl_registry listener

// Attaches the seat listener at bind. The compositor sends capabilities right
// away and libwayland drops events for a proxy with no listener.
static void neru_registry_global(
    void *data, struct wl_registry *registry, uint32_t name, const char *interface, uint32_t version) {
	neru_xkb_state *state = data;
	if (strcmp(interface, "wl_seat") == 0 && !state->wl_seat) {
		state->wl_seat = wl_registry_bind(registry, name, &wl_seat_interface, version < 7 ? version : 7);
		wl_seat_add_listener(state->wl_seat, &seat_listener, state);
	}
}

static void neru_registry_global_remove(void *data, struct wl_registry *registry, uint32_t name) {}

static const struct wl_registry_listener registry_listener = {
    .global = neru_registry_global,
    .global_remove = neru_registry_global_remove,
};

// Public API

neru_xkb_state *neru_xkb_state_create(void) {
	neru_xkb_state *state = calloc(1, sizeof(neru_xkb_state));
	if (!state)
		return NULL;

	state->display = wl_display_connect(NULL);
	if (!state->display) {
		free(state);
		return NULL;
	}

	struct wl_registry *registry = wl_display_get_registry(state->display);
	if (!registry) {
		neru_xkb_state_destroy(state);
		return NULL;
	}

	// Roundtrip 1 binds the seat, 2 delivers capabilities and asks for the
	// keyboard, 3 delivers the keymap. A keyboard gained during 3 gets its
	// keymap through neru_xkb_state_dispatch.
	wl_registry_add_listener(registry, &registry_listener, state);
	wl_display_roundtrip(state->display);
	wl_display_roundtrip(state->display);
	wl_display_roundtrip(state->display);
	wl_registry_destroy(registry);

	if (!state->wl_seat || wl_display_get_error(state->display)) {
		neru_xkb_state_destroy(state);
		return NULL;
	}

	state->kr.changed = 0;
	state->state = state->kr.state;

	return state;
}

int neru_xkb_state_dispatch(neru_xkb_state *state) {
	if (!state || !state->display)
		return -1;

	// libwayland read protocol: prepare, flush, read only if the socket has
	// data, never block.
	while (wl_display_prepare_read(state->display) != 0) {
		if (wl_display_dispatch_pending(state->display) < 0)
			return -1;
	}

	wl_display_flush(state->display);

	struct pollfd pfd = {.fd = wl_display_get_fd(state->display), .events = POLLIN};
	if (poll(&pfd, 1, 0) > 0) {
		if (wl_display_read_events(state->display) < 0)
			return -1;
	} else {
		wl_display_cancel_read(state->display);
	}

	if (wl_display_dispatch_pending(state->display) < 0)
		return -1;

	// A capabilities event above may have requested a keyboard. Flush so it
	// goes out with this poll.
	wl_display_flush(state->display);

	if (!state->kr.changed)
		return 0;

	state->kr.changed = 0;
	state->state = state->kr.state;
	return 1;
}

void neru_xkb_state_destroy(neru_xkb_state *state) {
	if (!state)
		return;

	// Unref kr.state. A keymap change and a connection error in one dispatch
	// leave kr.state new and state->state already freed.
	if (state->kr.state)
		xkb_state_unref(state->kr.state);
	if (state->kr.command_state)
		xkb_state_unref(state->kr.command_state);
	free(state->kr.requested_layout);
	if (state->wl_keyboard)
		wl_keyboard_destroy(state->wl_keyboard);
	if (state->wl_seat)
		wl_seat_destroy(state->wl_seat);
	if (state->display)
		wl_display_disconnect(state->display);

	free(state);
}

void neru_xkb_state_key(neru_xkb_state *state, uint16_t evdev_code, int is_press) {
	if (!state || !state->state)
		return;

	xkb_state_update_key(state->state, (xkb_keycode_t)evdev_code + 8, is_press ? XKB_KEY_DOWN : XKB_KEY_UP);
}

// Maps names of keysyms without a character to Neru's spelling. Folds NumLock
// off keypad keysyms to main keyboard names, and ISO_Left_Tab to Tab. Rows are
// keyed by xkb_keysym_get_name's answer, the first name in xkbcommon-keysyms.h
// (Prior and Next, never Page_Up and Page_Down). An alias row never matches.
static void neru_normalize_xkb_name(char *buf, size_t buf_size) {
	static const struct {
		const char *xkb;
		const char *canon;
	} table[] = {
	    // clang-format off: one row per line.
	    {"ISO_Left_Tab", "Tab"},
	    {"Prior", "PageUp"},
	    {"Next", "PageDown"},
	    {"KP_Enter", "Return"},
	    {"KP_Delete", "Delete"},
	    {"KP_Insert", "Insert"},
	    {"KP_Home", "Home"},
	    {"KP_End", "End"},
	    {"KP_Prior", "PageUp"},
	    {"KP_Next", "PageDown"},
	    {"KP_Up", "Up"},
	    {"KP_Down", "Down"},
	    {"KP_Left", "Left"},
	    {"KP_Right", "Right"},
	    {"KP_Begin", "5"},
	    {"Caps_Lock", "CapsLock"},
	    // clang-format on
	};

	for (size_t i = 0; i < sizeof(table) / sizeof(table[0]); i++) {
		if (strcmp(buf, table[i].xkb) == 0) {
			size_t len = strlen(table[i].canon);
			if (len < buf_size) {
				memmove(buf, table[i].canon, len + 1);
			}
			return;
		}
	}
}

// Names a resolved keysym like the X11 tap: by its character when it types
// one, else by name. Shifted keysym names aren't the character (Shift+[ is
// "braceleft"), so character first keeps both Linux backends in agreement.
// Space and control characters go by name, since " " gets trimmed downstream.
int neru_xkb_keysym_name(uint32_t keysym, char *buf, size_t buf_size) {
	if (!buf || buf_size == 0)
		return -1;

	if (keysym == XKB_KEY_NoSymbol)
		return -1;

	int written = xkb_keysym_to_utf8(keysym, buf, buf_size);
	if (written > 1 && (unsigned char)buf[0] > 0x20 && (unsigned char)buf[0] != 0x7f)
		return 0;

	xkb_keysym_get_name(keysym, buf, buf_size);
	if (buf[0] == '\0')
		return -1;

	neru_normalize_xkb_name(buf, buf_size);
	if (buf[0] == '\0')
		return -1;

	return 0;
}

int neru_xkb_state_key_get_name(neru_xkb_state *state, uint16_t evdev_code, char *buf, size_t buf_size) {
	if (!state || !state->state || !buf || buf_size == 0)
		return -1;

	xkb_keysym_t keysym = xkb_state_key_get_one_sym(state->state, (xkb_keycode_t)evdev_code + 8);

	return neru_xkb_keysym_name(keysym, buf, buf_size);
}

uint32_t neru_xkb_shift_mask(struct xkb_keymap *keymap) {
	xkb_mod_index_t shift = xkb_keymap_mod_get_index(keymap, XKB_MOD_NAME_SHIFT);
	return shift == XKB_MOD_INVALID ? 0 : (xkb_mod_mask_t)1 << shift;
}

// command_keysym resolves evdev_code in the reference layout with the live
// modifiers but those in drop. Without a command state it reads the live one.
static xkb_keysym_t command_keysym(neru_xkb_state *state, uint16_t evdev_code, xkb_mod_mask_t drop) {
	struct xkb_state *commands = state->kr.command_state;
	if (!commands)
		return xkb_state_key_get_one_sym(state->state, (xkb_keycode_t)evdev_code + 8);

	xkb_layout_index_t layout = state->kr.reference_layout;
	if (layout == XKB_LAYOUT_INVALID)
		layout = xkb_state_serialize_layout(state->state, XKB_STATE_LAYOUT_EFFECTIVE);

	xkb_state_update_mask(
	    commands, xkb_state_serialize_mods(state->state, XKB_STATE_MODS_DEPRESSED) & ~drop,
	    xkb_state_serialize_mods(state->state, XKB_STATE_MODS_LATCHED) & ~drop,
	    xkb_state_serialize_mods(state->state, XKB_STATE_MODS_LOCKED) & ~drop, 0, 0, layout);
	return xkb_state_key_get_one_sym(commands, (xkb_keycode_t)evdev_code + 8);
}

int neru_xkb_state_key_get_command_name(neru_xkb_state *state, uint16_t evdev_code, char *buf, size_t buf_size) {
	if (!state || !state->state || !buf || buf_size == 0)
		return -1;

	xkb_mod_mask_t shift = neru_xkb_shift_mask(xkb_state_get_keymap(state->state));
	return neru_xkb_keysym_name(command_keysym(state, evdev_code, shift), buf, buf_size);
}

// neru_xkb_printable reports whether utf8 is one printable character, not
// space or a control.
static int neru_xkb_printable(const char *utf8) {
	unsigned char first = (unsigned char)utf8[0];
	if (first <= 0x20 || first == 0x7f)
		return 0;

	// One character: a lead byte and its continuation bytes only.
	size_t len = strlen(utf8);
	size_t want = first < 0x80 ? 1 : first < 0xe0 ? 2 : first < 0xf0 ? 3 : 4;
	return len == want;
}

int neru_xkb_keysym_text(uint32_t keysym, char *buf, size_t buf_size) {
	if (!buf || buf_size == 0)
		return -1;

	int written = xkb_keysym_to_utf8(keysym, buf, buf_size);
	if (written <= 1 || !neru_xkb_printable(buf))
		return -1;

	return 0;
}

int neru_xkb_state_key_get_text(neru_xkb_state *state, uint16_t evdev_code, char *buf, size_t buf_size) {
	if (!state || !state->state)
		return -1;

	return neru_xkb_keysym_text(command_keysym(state, evdev_code, 0), buf, buf_size);
}

int neru_xkb_state_set_reference_layout(neru_xkb_state *state, const char *name) {
	if (!state)
		return 0;

	free(state->kr.requested_layout);
	state->kr.requested_layout = name && *name ? strdup(name) : NULL;

	// No keymap yet to match against. keymap_ready_load matches it when the
	// first keymap arrives.
	if (!state->kr.command_state) {
		state->kr.requested_found = 1;
		return 1;
	}

	choose_reference(&state->kr);
	return state->kr.requested_found;
}

int neru_xkb_state_reference_found(neru_xkb_state *state) { return state && state->kr.requested_found; }

int neru_xkb_state_layout_count(neru_xkb_state *state) {
	if (!state || !state->kr.command_state)
		return 0;

	return (int)xkb_keymap_num_layouts(xkb_state_get_keymap(state->kr.command_state));
}

const char *neru_xkb_state_layout_name(neru_xkb_state *state, int layout) {
	if (layout < 0 || layout >= neru_xkb_state_layout_count(state))
		return NULL;

	return xkb_keymap_layout_get_name(xkb_state_get_keymap(state->kr.command_state), (xkb_layout_index_t)layout);
}

int neru_xkb_state_reference_index(neru_xkb_state *state) {
	if (!state || state->kr.reference_layout == XKB_LAYOUT_INVALID)
		return -1;

	return (int)state->kr.reference_layout;
}

uint16_t neru_xkb_state_code_for_char(neru_xkb_state *state, uint32_t codepoint, int *shift) {
	*shift = 0;
	if (!state || !state->state)
		return 0;

	struct xkb_keymap *keymap = xkb_state_get_keymap(state->state);
	xkb_layout_index_t layout = state->kr.reference_layout;
	if (layout == XKB_LAYOUT_INVALID)
		layout = xkb_state_serialize_layout(state->state, XKB_STATE_LAYOUT_EFFECTIVE);

	// Base levels first, so a key that types it unshifted wins.
	for (xkb_level_index_t level = 0; level < 2; level++) {
		for (xkb_keycode_t key = xkb_keymap_min_keycode(keymap); key <= xkb_keymap_max_keycode(keymap); key++) {
			if (key < 8 || layout >= xkb_keymap_num_layouts_for_key(keymap, key) ||
			    level >= xkb_keymap_num_levels_for_key(keymap, key, layout))
				continue;

			const xkb_keysym_t *syms;
			int count = xkb_keymap_key_get_syms_by_level(keymap, key, layout, level, &syms);
			if (count == 1 && xkb_keysym_to_utf32(syms[0]) == codepoint) {
				*shift = (int)level;
				return (uint16_t)(key - 8);
			}
		}
	}

	return 0;
}

neru_xkb_state *neru_xkb_state_create_from_keymap(const char *keymap) {
	neru_xkb_state *state = calloc(1, sizeof(neru_xkb_state));
	if (!state)
		return NULL;

	keymap_ready_load(&state->kr, keymap);
	if (!state->kr.state) {
		free(state);
		return NULL;
	}

	state->state = state->kr.state;
	return state;
}

void neru_xkb_state_sync_leds(neru_xkb_state *state, int num_lock_on, int caps_lock_on) {
	if (!state || !state->state)
		return;

	struct xkb_keymap *keymap = xkb_state_get_keymap(state->state);
	if (!keymap)
		return;

	xkb_mod_mask_t depressed = xkb_state_serialize_mods(state->state, XKB_STATE_MODS_DEPRESSED);
	xkb_mod_mask_t latched = xkb_state_serialize_mods(state->state, XKB_STATE_MODS_LATCHED);
	xkb_mod_mask_t locked = xkb_state_serialize_mods(state->state, XKB_STATE_MODS_LOCKED);
	xkb_layout_index_t group = xkb_state_serialize_layout(state->state, XKB_STATE_LAYOUT_LOCKED);

	xkb_mod_mask_t new_locked = locked;
	int changed = 0;

	xkb_mod_index_t num_idx = xkb_keymap_mod_get_index(keymap, "Mod2");
	if (num_idx != XKB_MOD_INVALID) {
		int cur = (locked >> num_idx) & 1;
		if (cur != num_lock_on) {
			new_locked ^= (xkb_mod_mask_t)1 << num_idx;
			changed = 1;
		}
	}

	xkb_mod_index_t caps_idx = xkb_keymap_mod_get_index(keymap, "Lock");
	if (caps_idx != XKB_MOD_INVALID) {
		int cur = (locked >> caps_idx) & 1;
		if (cur != caps_lock_on) {
			new_locked ^= (xkb_mod_mask_t)1 << caps_idx;
			changed = 1;
		}
	}

	if (changed) {
		xkb_state_update_mask(state->state, depressed, latched, new_locked, 0, 0, group);
	}
}
