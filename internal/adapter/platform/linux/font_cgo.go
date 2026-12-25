//go:build linux && cgo

package linux

/*
#include <fontconfig/fontconfig.h>
#include <stdlib.h>
#include <string.h>

// Reports whether fontconfig has a font of the given family (ignoring case and
// blanks). Returns 1 when installed, 0 when not, -1 when fontconfig is unusable.
// Lists fonts because FcFontMatch always returns something and cannot say
// whether the asked-for family is what would render.
static int fc_family_installed(const char *family) {
	if (!family || !*family) {
		return 0;
	}
	if (!FcInit()) {
		return -1;
	}

	FcPattern *pat = FcPatternCreate();
	if (!pat) {
		return -1;
	}

	if (!FcPatternAddString(pat, FC_FAMILY, (const FcChar8 *)family)) {
		FcPatternDestroy(pat);

		return -1;
	}

	FcObjectSet *props = FcObjectSetBuild(FC_FAMILY, (char *)NULL);
	if (!props) {
		FcPatternDestroy(pat);

		return -1;
	}

	FcFontSet *fonts = FcFontList(NULL, pat, props);
	FcObjectSetDestroy(props);
	FcPatternDestroy(pat);

	if (!fonts) {
		return -1;
	}

	int installed = fonts->nfont > 0 ? 1 : 0;
	FcFontSetDestroy(fonts);

	return installed;
}

// Returns the family name fontconfig would render for the given input, or NULL
// if it cannot be resolved. The caller must free the returned string.
static char *fc_substitute_family(const char *family) {
	if (!family || !*family) {
		return NULL;
	}
	if (!FcInit()) {
		return NULL;
	}

	FcPattern *pat = FcNameParse((const FcChar8 *)family);
	if (!pat) {
		return NULL;
	}

	FcConfigSubstitute(NULL, pat, FcMatchPattern);
	FcDefaultSubstitute(pat);

	FcResult result = FcResultNoMatch;
	FcPattern *match = FcFontMatch(NULL, pat, &result);
	FcPatternDestroy(pat);

	if (!match || result != FcResultMatch) {
		if (match) {
			FcPatternDestroy(match);
		}

		return NULL;
	}

	FcChar8 *matched_family = NULL;
	char *out = NULL;
	if (FcPatternGetString(match, FC_FAMILY, 0, &matched_family) == FcResultMatch
		&& matched_family) {
		out = strdup((const char *)matched_family);
	}
	FcPatternDestroy(match);

	return out;
}
*/
import "C"

import (
	"unsafe"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/fontcache"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// NewFontResolver returns a fontconfig ports.FontResolver that caches each
// family for the process lifetime.
func NewFontResolver() ports.FontResolver {
	resolver := &fontconfigResolver{}
	resolver.cache = fontcache.New(resolver.resolve)

	return resolver
}

// fontconfigResolver implements ports.FontResolver with libfontconfig, falling
// back to a generic family when one isn't installed.
type fontconfigResolver struct {
	cache *fontcache.Resolver
}

// Resolve implements ports.FontResolver.
func (r *fontconfigResolver) Resolve(family string) string {
	return r.cache.Resolve(family)
}

// resolve maps family to a concrete one and checks fontconfig has it. If so
// it returns the name as written, per ports.FontResolver. If not it returns
// fontconfig's substitute for the generic, so machines without DejaVu still
// get an installed family. Don't ask fontconfig what it would render, since
// it always matches something.
func (r *fontconfigResolver) resolve(family string) string {
	mapped := linuxFamilies.Resolve(family)

	presence := lookUpFamily(mapped)

	if presence == familyMissing {
		return substituteFamily(defaultForMapped(mapped))
	}

	// familyPresent, or familyUnknown, which acts like the non-cgo build.
	return mapped
}

// familyPresence is what fontconfig knows about a family.
type familyPresence int

const (
	// familyUnknown means fontconfig was unusable.
	familyUnknown familyPresence = iota
	// familyMissing means fontconfig has no font of that family.
	familyMissing
	// familyPresent means fontconfig has the family installed.
	familyPresent
)

// lookUpFamily asks fontconfig whether it has the given family.
func lookUpFamily(family string) familyPresence {
	cFamily := C.CString(family)
	defer C.free(unsafe.Pointer(cFamily))

	switch C.fc_family_installed(cFamily) {
	case 1:
		return familyPresent
	case 0:
		return familyMissing
	default:
		return familyUnknown
	}
}

// substituteFamily returns the family fontconfig would render for family, or
// family itself if fontconfig has no answer. Only called with the DejaVu
// baselines, so it yields the machine's own generic.
func substituteFamily(family string) string {
	cFamily := C.CString(family)
	defer C.free(unsafe.Pointer(cFamily))

	matched := C.fc_substitute_family(cFamily)
	if matched == nil {
		return family
	}

	defer C.free(unsafe.Pointer(matched))

	if got := C.GoString(matched); got != "" {
		return got
	}

	return family
}
