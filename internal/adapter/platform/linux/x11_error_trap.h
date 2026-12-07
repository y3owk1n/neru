#ifndef X11_ERROR_TRAP_H
#define X11_ERROR_TRAP_H

#include <X11/Xlib.h>

// Records X protocol errors, which Xlib's default handler would exit on.
// XSetErrorHandler is process global, so one trap under one lock serves every
// Display. It claims only its display's errors and forwards the rest. Keep
// trapped sections short, since every other trap waits behind them.

// Installs the trap for display and takes the lock. Pair every call with
// neru_x11_error_trap_end on the same display.
void neru_x11_error_trap_begin(Display *display);

// Syncs display, restores the previous handler, releases the lock, and
// returns 1 when display raised a protocol error while trapped.
int neru_x11_error_trap_end(Display *display);

#endif /* X11_ERROR_TRAP_H */
