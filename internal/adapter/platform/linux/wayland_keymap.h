#ifndef NERU_WAYLAND_KEYMAP_H
#define NERU_WAYLAND_KEYMAP_H

#include <stddef.h>
#include <stdint.h>

struct neru_xkb_state;
typedef struct neru_xkb_state neru_xkb_state;

// Connects to the Wayland display and reads the keymap through wl_keyboard.
// Until a keymap arrives (no keyboard yet, or not sent) name lookups fail and
// neru_xkb_state_dispatch delivers it later. NULL when there's no display or
// seat, or the connection failed.
neru_xkb_state *neru_xkb_state_create(void);

// Reads whatever the compositor sent since the last call, without blocking, so
// a replaced keymap (layout or option change) takes effect. Returns 1 when a
// keymap arrived, 0 when none did, -1 when the connection is gone and the state
// must be rebuilt.
int neru_xkb_state_dispatch(neru_xkb_state *state);

// Destroys the xkb_state and its Wayland resources.
void neru_xkb_state_destroy(neru_xkb_state *state);

// Feeds a key press (is_press=1) or release (is_press=0) to the xkb_state.
void neru_xkb_state_key(neru_xkb_state *state, uint16_t evdev_code, int is_press);

// Writes the key name for evdev_code in the live layout into buf. 0 on
// success, -1 on failure.
int neru_xkb_state_key_get_name(neru_xkb_state *state, uint16_t evdev_code, char *buf, size_t buf_size);

// Writes the name a key has for Neru's bindings. Live modifiers but Shift
// apply in the reference layout, the keymap's first ASCII capable one, whatever
// is active. Shift is left out, as on macOS, so Shift+; is not Shift+:. Without
// an ASCII capable layout it uses the live one. Same contract as
// neru_xkb_state_key_get_name.
int neru_xkb_state_key_get_command_name(neru_xkb_state *state, uint16_t evdev_code, char *buf, size_t buf_size);

// Writes the character evdev_code types in the reference layout with every
// live modifier, Shift included. That is the name Linux gave the key before
// Shift left key names (":" for Shift+;). 0 on success, -1 when it types
// nothing printable.
int neru_xkb_state_key_get_text(neru_xkb_state *state, uint16_t evdev_code, char *buf, size_t buf_size);

// Writes the character keysym types. 0 on success, -1 when it types nothing
// printable. X11 keysyms are the same values.
int neru_xkb_keysym_text(uint32_t keysym, char *buf, size_t buf_size);

struct xkb_keymap;

// Returns the Shift modifier's bit in keymap, 0 when it has none.
uint32_t neru_xkb_shift_mask(struct xkb_keymap *keymap);

// Forces the reference layout to the one whose XKB name matches name (case
// insensitive). NULL or "" restores the automatic choice. The name is matched
// again on every later keymap. Returns 1 when the keymap has it, the choice is
// automatic, or there's no keymap yet. Returns 0 otherwise, and the automatic
// choice applies until a keymap with it arrives.
int neru_xkb_state_set_reference_layout(neru_xkb_state *state, const char *name);

// Whether the keymap has the forced layout. 1 when none is forced.
int neru_xkb_state_reference_found(neru_xkb_state *state);

// Layout count and the XKB name of one layout (NULL if unnamed), for listing.
// The name lives until the keymap is replaced.
int neru_xkb_state_layout_count(neru_xkb_state *state);
const char *neru_xkb_state_layout_name(neru_xkb_state *state, int layout);

// Index of the reference layout, or -1 when keys resolve in the live one.
int neru_xkb_state_reference_index(neru_xkb_state *state);

// Evdev code of the key that types the Unicode character in the reference
// layout, at its base or Shift level, for feeding it. *shift says it takes
// Shift. 0 when no key types it.
uint16_t neru_xkb_state_code_for_char(neru_xkb_state *state, uint32_t codepoint, int *shift);

// Builds a state from wl_keyboard.keymap format text, with no display, so it
// never gets a new keymap. For tests pinning names against real layouts. Free
// with neru_xkb_state_destroy. NULL when the text doesn't compile.
neru_xkb_state *neru_xkb_state_create_from_keymap(const char *keymap);

// Names a resolved keysym: its character when it types one, else the keysym
// name folded to Neru's spelling. The rule neru_xkb_state_key_get_name uses,
// and the overlay keyboard fallback's. 0 on success, -1 when the keysym has
// no name.
int neru_xkb_keysym_name(uint32_t keysym, char *buf, size_t buf_size);

void neru_xkb_state_sync_leds(neru_xkb_state *state, int num_lock_on, int caps_lock_on);

#endif
