//go:build windows

package windows

import (
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/fontcache"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/fontgeneric"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

const (
	defaultWindowsSans  = "Segoe UI"
	defaultWindowsMono  = "Consolas"
	defaultWindowsSerif = "Cambria"

	// lfFaceSize is LF_FACESIZE, the LOGFONTW face name length including the
	// terminator.
	lfFaceSize     = 32
	defaultCharset = 1
)

// windowsFamilies is what the generic aliases mean on Windows.
var windowsFamilies = fontgeneric.Families{
	Sans:  defaultWindowsSans,
	Serif: defaultWindowsSerif,
	Mono:  defaultWindowsMono,
}

// logFontW mirrors LOGFONTW. Only lfCharSet and lfFaceName take part in an
// EnumFontFamiliesExW query.
type logFontW struct {
	height         int32
	width          int32
	escapement     int32
	orientation    int32
	weight         int32
	italic         byte
	underline      byte
	strikeOut      byte
	charSet        byte
	outPrecision   byte
	clipPrecision  byte
	quality        byte
	pitchAndFamily byte
	faceName       [lfFaceSize]uint16
}

var (
	procEnumFontFamiliesExW = gdi32.NewProc("EnumFontFamiliesExW")

	// fontEnumProcPtr is allocated once for the process (see
	// displayWndProcPtr).
	fontEnumProcPtr = sync.OnceValue(func() uintptr {
		return syscall.NewCallback(fontEnumProc)
	})

	// fontEnumMu serializes enumerations so fontEnumFound belongs to one query.
	// It's a global because a Go pointer passed as LPARAM may not survive the
	// callback growing the stack.
	fontEnumMu    sync.Mutex
	fontEnumFound bool
)

// fontEnumProc is the FONTENUMPROCW for EnumFontFamiliesExW. Any call means a
// match, so it records that and returns 0 to stop.
func fontEnumProc(_, _ uintptr, _ uint32, _ uintptr) uintptr {
	fontEnumFound = true
	return 0
}

// NewFontResolver returns a GDI backed ports.FontResolver. Each family is
// resolved on first use and cached for the process lifetime.
func NewFontResolver() ports.FontResolver {
	return &winFontResolver{cache: fontcache.New(resolveWindowsFamily)}
}

// winFontResolver implements ports.FontResolver. It maps generic aliases to
// Windows families and falls back to sans when GDI says a family is missing.
type winFontResolver struct {
	cache *fontcache.Resolver
}

// Resolve implements ports.FontResolver.
func (r *winFontResolver) Resolve(family string) string {
	return r.cache.Resolve(family)
}

// resolveWindowsFamily maps family to a concrete name and returns it as written
// if installed, else the sans default (same rule as the Linux resolver). When
// GDI can't be queried the name passes through and the text layer substitutes.
func resolveWindowsFamily(family string) string {
	mapped := windowsFamilies.Resolve(family)
	if familyInstalled(mapped) == familyMissing {
		return defaultWindowsSans
	}

	return mapped
}

// familyPresence is what GDI reports about a family. Unknown means the device
// context failed.
type familyPresence int

const (
	familyUnknown familyPresence = iota
	familyMissing
	familyPresent
)

// familyInstalled asks GDI whether an installed face has this family name,
// compared case insensitively. A name longer than LOGFONTW allows counts as
// missing.
func familyInstalled(family string) familyPresence {
	name, err := windows.UTF16FromString(family)
	if err != nil || len(name) > lfFaceSize {
		return familyMissing
	}

	fontEnumMu.Lock()
	defer fontEnumMu.Unlock()

	hdc, _, _ := procCreateCompatibleDC.Call(0)
	if hdc == 0 {
		return familyUnknown
	}

	defer func() { discardCall(procDeleteDC.Call(hdc)) }()

	logFont := logFontW{charSet: defaultCharset}
	copy(logFont.faceName[:], name)

	fontEnumFound = false

	discardCall(procEnumFontFamiliesExW.Call(
		hdc,
		uintptr(unsafe.Pointer(&logFont)),
		fontEnumProcPtr(),
		0,
		0,
	))

	if fontEnumFound {
		return familyPresent
	}

	return familyMissing
}
