#ifndef X11_ACCESSIBILITY_H
#define X11_ACCESSIBILITY_H

#include <X11/Xlib.h>
#include <X11/Xutil.h>
#include <X11/keysym.h>

/* Size of the XQueryKeymap vector and the keycodes it covers. Fixed by the core
 * protocol. */
#define NERU_AX_KEYMAP_BYTES 32
#define NERU_AX_KEYMAP_BITS (NERU_AX_KEYMAP_BYTES * 8)

Display *neru_ax_open_display(void);
void neru_ax_close_display(Display *display);
/* _NET_ACTIVE_WINDOW reads live only in x11_system.h
 * (neru_x11_get_active_window, neru_x11_get_window_pid,
 * neru_x11_get_window_class). Don't copy them here. */
int neru_ax_move_pointer(Display *display, int x, int y);
int neru_ax_button(Display *display, unsigned int button, int pressed);
unsigned int neru_ax_keysym_to_keycode(Display *display, KeySym keysym);
void neru_ax_sync(Display *display);
unsigned int neru_ax_keycode_for_char(Display *display, unsigned int codepoint, int *shift);
void neru_ax_query_keymap(Display *display, char *keys32);
int neru_ax_keycode_is_held(const char *keys32, unsigned int keycode);
void neru_ax_key_event(Display *display, unsigned int keycode, int pressed);

#endif /* X11_ACCESSIBILITY_H */
