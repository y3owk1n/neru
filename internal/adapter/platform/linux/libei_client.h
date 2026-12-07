#ifndef LIBEI_CLIENT_H
#define LIBEI_CLIENT_H

#include <stdint.h>

// libei input injection for compositors without zwlr_virtual_pointer_v1 (KWin).
// liboeffis or the Go portal code opens an org.freedesktop.portal.RemoteDesktop
// session and yields an EIS socket, and libei emits pointer, button, scroll and
// key events on it. Input only. Screens and overlays stay on the wlroots client.

typedef struct NeruEiClient NeruEiClient;

// Opens a RemoteDesktop portal session and a libei sender, blocking until the
// absolute pointer is ready or timeout_ms elapses. The user must approve a
// consent dialog. NULL on denial, timeout, or setup failure.
//
// liboeffis has no restore token, so the dialog shows on every start. Fallback
// for when the Go portal handshake fails. neru_ei_connect_fd is the reusable
// path.
NeruEiClient *neru_ei_connect(int timeout_ms);

// Attaches a libei sender to an EIS socket from
// org.freedesktop.portal.RemoteDesktop.ConnectToEIS, blocking until the
// absolute pointer is ready or timeout_ms elapses. Can reuse a stored grant,
// since the Go caller presents the restore token.
//
// Always takes ownership of eis_fd. libei closes it at teardown, or it's
// closed before returning NULL. NULL on timeout or setup failure.
NeruEiClient *neru_ei_connect_fd(int eis_fd, int timeout_ms);

// Tears down the libei context and portal session.
void neru_ei_disconnect(NeruEiClient *c);

// Moves the absolute pointer to global compositor coordinates (logical
// pixels). Returns 1 on success.
int neru_ei_move_abs(NeruEiClient *c, int x, int y);

// Presses (pressed != 0) or releases a pointer button, as an evdev code (0x110
// for BTN_LEFT). Returns 1 on success.
int neru_ei_button(NeruEiClient *c, int button, int pressed);

// Emits a scroll. axis 0 is vertical, 1 horizontal. delta is logical pixels,
// positive down or right. Fractions of a notch are fine (animated scroll).
// Returns 1 on success.
int neru_ei_scroll(NeruEiClient *c, int axis, double delta);

// Emits a wheel click scroll. axis 0 is vertical, 1 horizontal. value120 is in
// 120ths of a click, positive down or right. Returns 1 on success.
int neru_ei_scroll_discrete(NeruEiClient *c, int axis, int value120);

// Presses or releases an evdev keycode. Returns 1 on success, 0 when the
// session has no keyboard.
int neru_ei_key(NeruEiClient *c, int keycode, int pressed);

// Count of modifier bits the compositor's reports have turned on, read without
// blocking. Mutter can deliver a pointer event sent right after a modifier
// press before the modifier, and its report is the only sign it took effect.
uint32_t neru_ei_modifiers_risen(NeruEiClient *c);

// Whether the granted session has a keyboard.
int neru_ei_has_keyboard(NeruEiClient *c);

#endif /* LIBEI_CLIENT_H */
