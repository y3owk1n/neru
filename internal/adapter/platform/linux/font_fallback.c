#include "font_fallback.h"

#include <cairo/cairo.h>
#include <fontconfig/fontconfig.h>
#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>

// A draw asks again for the same few texts, such as the word under vim's
// cursor, so the last answers are kept. Sorting every font takes milliseconds.
// An answer is kept under a hash of its family and text, never the text, since
// the text can be what vim read off the screen. Two texts sharing a hash at
// worst draw one in a font that misses some of its characters.
#define NERU_FONT_CACHE_SIZE 32
#define NERU_FONT_FAMILY_SIZE 256

typedef struct {
	uint64_t key;
	char family[NERU_FONT_FAMILY_SIZE];
} NeruFontCacheEntry;

static pthread_mutex_t neru_font_cache_mutex = PTHREAD_MUTEX_INITIALIZER;
static NeruFontCacheEntry neru_font_cache[NERU_FONT_CACHE_SIZE];
static int neru_font_cache_next;

// neru_font_key is the FNV-1a hash of family, a line break and text. Zero
// marks an empty entry, so a hash of zero is moved to one.
static uint64_t neru_font_key(const char *family, const char *text) {
	uint64_t hash = 14695981039346656037ULL;
	const char *parts[] = {family, "\n", text};

	for (int i = 0; i < 3; i++) {
		for (const unsigned char *at = (const unsigned char *)parts[i]; *at; at++) {
			hash ^= *at;
			hash *= 1099511628211ULL;
		}
	}

	return hash == 0 ? 1 : hash;
}

static int neru_font_is_ascii(const char *text) {
	for (const unsigned char *at = (const unsigned char *)text; *at; at++) {
		if (*at >= 0x80)
			return 0;
	}

	return 1;
}

// neru_font_covering finds the first font, in fontconfig's order for family,
// whose characters include every one of text's. Returns 1 and writes its
// family to out when there is one.
static int neru_font_covering(const char *family, const char *text, char *out, size_t out_len) {
	FcCharSet *need = FcCharSetCreate();
	if (need == NULL)
		return 0;

	const FcChar8 *at = (const FcChar8 *)text;
	int left = (int)strlen(text);
	while (left > 0) {
		FcChar32 character = 0;
		int used = FcUtf8ToUcs4(at, &character, left);
		if (used <= 0)
			break;

		if (character > ' ')
			FcCharSetAddChar(need, character);

		at += used;
		left -= used;
	}

	FcPattern *pattern = FcPatternCreate();
	int found = 0;

	if (pattern != NULL && FcPatternAddString(pattern, FC_FAMILY, (const FcChar8 *)family) &&
	    FcPatternAddCharSet(pattern, FC_CHARSET, need)) {
		FcConfigSubstitute(NULL, pattern, FcMatchPattern);
		FcDefaultSubstitute(pattern);

		FcResult result;
		FcFontSet *fonts = FcFontSort(NULL, pattern, FcFalse, NULL, &result);

		for (int i = 0; fonts != NULL && i < fonts->nfont && !found; i++) {
			FcCharSet *has = NULL;
			FcChar8 *name = NULL;
			if (FcPatternGetCharSet(fonts->fonts[i], FC_CHARSET, 0, &has) == FcResultMatch &&
			    FcCharSetIsSubset(need, has) &&
			    FcPatternGetString(fonts->fonts[i], FC_FAMILY, 0, &name) == FcResultMatch) {
				snprintf(out, out_len, "%s", (const char *)name);
				found = 1;
			}
		}

		if (fonts != NULL)
			FcFontSetDestroy(fonts);
	}

	if (pattern != NULL)
		FcPatternDestroy(pattern);
	FcCharSetDestroy(need);

	return found;
}

void neru_font_family_for_text(const char *family, const char *text, char *out, size_t out_len) {
	if (family == NULL || family[0] == '\0')
		family = "sans-serif";

	snprintf(out, out_len, "%s", family);

	if (text == NULL || neru_font_is_ascii(text))
		return;

	uint64_t key = neru_font_key(family, text);

	pthread_mutex_lock(&neru_font_cache_mutex);

	for (int i = 0; i < NERU_FONT_CACHE_SIZE; i++) {
		if (neru_font_cache[i].key == key) {
			snprintf(out, out_len, "%s", neru_font_cache[i].family);
			pthread_mutex_unlock(&neru_font_cache_mutex);

			return;
		}
	}

	char covering[NERU_FONT_FAMILY_SIZE];
	if (FcInit() && neru_font_covering(family, text, covering, sizeof(covering)))
		snprintf(out, out_len, "%s", covering);

	NeruFontCacheEntry *entry = &neru_font_cache[neru_font_cache_next];
	entry->key = key;
	snprintf(entry->family, sizeof(entry->family), "%s", out);
	neru_font_cache_next = (neru_font_cache_next + 1) % NERU_FONT_CACHE_SIZE;

	pthread_mutex_unlock(&neru_font_cache_mutex);
}

// The probe's verdicts for the last few families asked. A draw asks for the
// configured family and, for text it lacks, the family that covers it.
#define NERU_FONT_PROBE_CACHE_SIZE 8

typedef struct {
	char family[NERU_FONT_FAMILY_SIZE];
	int draws;
} NeruFontProbeEntry;

static pthread_mutex_t neru_font_probe_mutex = PTHREAD_MUTEX_INITIALIZER;
static NeruFontProbeEntry neru_font_probe_cache[NERU_FONT_PROBE_CACHE_SIZE];
static int neru_font_probe_next;

// neru_font_draws reports whether cairo's toy API can draw with family.
//
// On some cairo and fontconfig setups, such as certain Nix closures on
// non-NixOS hosts, cairo_show_text with a specific family, even "DejaVu Sans",
// fails with CAIRO_STATUS_NO_MEMORY. That leaves the context in an error state,
// and every later draw on it does nothing. Generic families resolve there. The
// probe runs on a throwaway context, so a failure cannot break a real one.
static int neru_font_draws(const char *family) {
	pthread_mutex_lock(&neru_font_probe_mutex);

	for (int i = 0; i < NERU_FONT_PROBE_CACHE_SIZE; i++) {
		NeruFontProbeEntry *entry = &neru_font_probe_cache[i];
		if (entry->family[0] != '\0' && strncmp(entry->family, family, sizeof(entry->family)) == 0) {
			int draws = entry->draws;
			pthread_mutex_unlock(&neru_font_probe_mutex);

			return draws;
		}
	}

	cairo_surface_t *probe = cairo_image_surface_create(CAIRO_FORMAT_ARGB32, 8, 8);
	cairo_t *cr = cairo_create(probe);
	cairo_select_font_face(cr, family, CAIRO_FONT_SLANT_NORMAL, CAIRO_FONT_WEIGHT_NORMAL);
	cairo_set_font_size(cr, 10.0);
	cairo_move_to(cr, 0.0, 6.0);
	cairo_show_text(cr, "A");
	int draws = cairo_status(cr) == CAIRO_STATUS_SUCCESS;
	cairo_destroy(cr);
	cairo_surface_destroy(probe);

	NeruFontProbeEntry *entry = &neru_font_probe_cache[neru_font_probe_next];
	snprintf(entry->family, sizeof(entry->family), "%s", family);
	entry->draws = draws;
	neru_font_probe_next = (neru_font_probe_next + 1) % NERU_FONT_PROBE_CACHE_SIZE;

	pthread_mutex_unlock(&neru_font_probe_mutex);

	return draws;
}

void neru_font_family_to_draw(const char *family, const char *text, char *out, size_t out_len) {
	const char *drawable = "sans-serif";
	if (family != NULL && family[0] != '\0' && neru_font_draws(family))
		drawable = family;

	neru_font_family_for_text(drawable, text, out, out_len);

	// The family covering text is a concrete font, which can fail where the
	// generic one does not.
	if (strcmp(out, drawable) != 0 && !neru_font_draws(out))
		snprintf(out, out_len, "%s", drawable);
}
