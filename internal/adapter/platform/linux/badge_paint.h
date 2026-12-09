#ifndef BADGE_PAINT_H
#define BADGE_PAINT_H

#include <cairo/cairo.h>

// Badge surfaces per overlay: the mode indicator and the sticky modifiers
// indicator.
#define NERU_BADGE_SLOTS 2

// Everything a badge's pixels depend on. A badge that moved but kept an equal
// look isn't repainted.
typedef struct {
	int width;   // badge rectangle, without the stroke padding
	int height;  // around it
	int pad;     // transparent margin each side, for the stroke
	double scale;
	unsigned int fill;
	unsigned int stroke;
	double stroke_width;  // 0 for no outline
	double radius;        // corner radius, 0 for square corners
	unsigned int text_color;
	double font_size;
	int bold;
	char text[128];
	char family[256];
} NeruBadgeLook;

// Reports whether two looks paint the same pixels.
int neru_badge_look_equal(const NeruBadgeLook *a, const NeruBadgeLook *b);

// Clears cr and paints look: a filled rounded rectangle at (pad, pad), stroked
// when stroke_width > 0, with its text centered. cr is in badge surface
// coordinates, HiDPI scale applied.
void neru_badge_paint(cairo_t *cr, const NeruBadgeLook *look);

#endif /* BADGE_PAINT_H */
