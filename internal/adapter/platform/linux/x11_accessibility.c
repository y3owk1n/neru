#include "x11_accessibility.h"

#include <X11/XKBlib.h>
#include <X11/Xlib.h>
#include <X11/Xutil.h>
#include <X11/extensions/XTest.h>
#include <X11/keysym.h>
#include <stdlib.h>
#include <xkbcommon/xkbcommon.h>

Display *neru_ax_open_display(void) { return XOpenDisplay(NULL); }

void neru_ax_close_display(Display *display) {
	if (display != NULL) {
		XCloseDisplay(display);
	}
}

int neru_ax_move_pointer(Display *display, int x, int y) {
	int ok = XTestFakeMotionEvent(display, -1, x, y, CurrentTime);
	XFlush(display);
	return ok;
}

int neru_ax_button(Display *display, unsigned int button, int pressed) {
	int ok = XTestFakeButtonEvent(display, button, pressed ? True : False, CurrentTime);
	XFlush(display);
	return ok;
}

/* Keycode carrying keysym, or 0 when the live keymap has none (a layout
 * without right Alt). */
unsigned int neru_ax_keysym_to_keycode(Display *display, KeySym keysym) {
	return (unsigned int)XKeysymToKeycode(display, keysym);
}

/* Waits until the server has handled every request sent so far. */
void neru_ax_sync(Display *display) { XSync(display, False); }

/* Keycode that types the Unicode character in the active group, at its base or
 * Shift level, for feeding it. *shift says it takes Shift. 0 when none does.
 * X and xkbcommon number keysyms the same. */
unsigned int neru_ax_keycode_for_char(Display *display, unsigned int codepoint, int *shift) {
	*shift = 0;

	XkbStateRec state;
	if (XkbGetState(display, XkbUseCoreKbd, &state) != Success)
		return 0;

	XkbDescPtr xkb = XkbGetMap(display, XkbKeyTypesMask | XkbKeySymsMask, XkbUseCoreKbd);
	if (!xkb)
		return 0;

	// Base levels first, so a key that types it unshifted wins.
	unsigned int found = 0;
	for (int level = 0; level < 2 && found == 0; level++) {
		for (int key = xkb->min_key_code; found == 0 && key <= xkb->max_key_code; key++) {
			int groups = XkbKeyNumGroups(xkb, key);
			if (groups == 0)
				continue;

			// A key with fewer groups wraps, the XKB default.
			int group = state.group % groups;
			if (level < XkbKeyGroupWidth(xkb, key, group) &&
			    xkb_keysym_to_utf32(XkbKeySymEntry(xkb, key, level, group)) == codepoint) {
				found = (unsigned int)key;
				*shift = level;
			}
		}
	}

	XkbFreeKeyboard(xkb, 0, True);
	return found;
}

/* Fills the 32-byte XQueryKeymap vector, one bit per keycode. The only way to
 * learn what the user is physically holding. */
void neru_ax_query_keymap(Display *display, char *keys32) { XQueryKeymap(display, keys32); }

/* Reports whether keycode is down in a vector neru_ax_query_keymap filled. */
int neru_ax_keycode_is_held(const char *keys32, unsigned int keycode) {
	if (keycode >= NERU_AX_KEYMAP_BITS) {
		return 0;
	}

	unsigned char byte = (unsigned char)keys32[keycode / 8];

	return (byte >> (keycode % 8)) & 1;
}

/* Presses or releases keycode through XTEST. Takes the keymap's keycode, so a
 * key read as held is the key that gets released. */
void neru_ax_key_event(Display *display, unsigned int keycode, int pressed) {
	if (keycode == 0) {
		return;
	}

	XTestFakeKeyEvent(display, (KeyCode)keycode, pressed ? True : False, CurrentTime);
	XFlush(display);
}
