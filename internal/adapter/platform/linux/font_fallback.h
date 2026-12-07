#ifndef FONT_FALLBACK_H
#define FONT_FALLBACK_H

#include <stddef.h>

// Writes to out the family cairo should draw text in. That's family when its
// fontconfig match covers every character of text, else the first font that
// does. cairo's toy API never falls back, so a font without Chinese draws a box
// per Chinese character. ASCII and uncovered text keep family. Thread safe.
void neru_font_family_for_text(const char *family, const char *text, char *out, size_t out_len);

// Writes to out the family an overlay draws text in. Like
// neru_font_family_for_text, but starts from "sans-serif" when cairo can't
// draw family, and keeps the starting family when cairo can't draw the
// covering one either. Thread safe.
void neru_font_family_to_draw(const char *family, const char *text, char *out, size_t out_len);

#endif /* FONT_FALLBACK_H */
