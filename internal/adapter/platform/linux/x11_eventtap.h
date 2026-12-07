#ifndef X11_EVENTTAP_H
#define X11_EVENTTAP_H

#include <X11/Xlib.h>
#include <X11/Xutil.h>
#include <X11/keysym.h>

Display *neru_eventtap_open(void);
void neru_eventtap_close(Display *display);
int neru_eventtap_set_detectable_autorepeat(Display *display);
int neru_eventtap_grab_keyboard(Display *display);
void neru_eventtap_ungrab_keyboard(Display *display);
int neru_eventtap_pending(Display *display);
int neru_eventtap_next(Display *display, XEvent *event);
int neru_eventtap_post_modifier(const char *modifier, int is_down);

// Mask of the keymap's ASCII capable layouts, bit g for layout g.
// x11ReferenceGroup in the tap uses it.
unsigned neru_eventtap_ascii_groups(Display *display);

// Copies up to max layout XKB names into names and returns the count. Caller
// frees each. Unnamed layouts get "".
int neru_eventtap_layout_names(Display *display, char **names, int max);

// Current layout, or -1 when the server doesn't say.
int neru_eventtap_active_group(Display *display);

#endif /* X11_EVENTTAP_H */
