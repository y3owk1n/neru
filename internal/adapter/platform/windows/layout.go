//go:build windows

package windows

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Picks the keyboard layout punctuation is named in. Letters and digits keep
// their VK codes on every layout, but VK_OEM_* characters come from the layout.
// The reference layout is the active one if its letter row types ASCII, else
// the first installed one that does, else the active one. Same rule as X11 and
// macOS.

const (
	// mapvkVscToVk is MAPVK_VSC_TO_VK, scan code to virtual key in a layout.
	mapvkVscToVk = 1

	// toUnicodeNoStateChange is ToUnicodeEx flag bit 2 (Windows 10 1607+). It
	// leaves keyboard state alone so a pending dead key survives.
	toUnicodeNoStateChange = 0x4

	// Letter row scan codes, Q to P on US.
	letterRowFirstScan = 0x10
	letterRowLastScan  = 0x19

	// maxKeyboardLayouts bounds GetKeyboardLayoutList.
	maxKeyboardLayouts = 64

	// A layout handle's high word encodes its kind.
	layoutHighWordShift = 16
	layoutKindMask      = 0xF000
	layoutKindVariant   = 0xF000
	layoutKindIME       = 0xE000

	// keyboardLayoutsKey has one subkey per keyboard layout identifier.
	keyboardLayoutsKey = `SYSTEM\CurrentControlSet\Control\Keyboard Layouts`

	// referenceLayoutPollInterval is the layout switch poll. Punctuation
	// hotkeys lag a switch by at most this.
	referenceLayoutPollInterval = time.Second
)

var (
	procGetKeyboardLayout        = user32.NewProc("GetKeyboardLayout")
	procGetKeyboardLayoutList    = user32.NewProc("GetKeyboardLayoutList")
	procGetWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")
	procMapVirtualKeyExW         = user32.NewProc("MapVirtualKeyExW")
	procToUnicodeEx              = user32.NewProc("ToUnicodeEx")
	procVkKeyScanExW             = user32.NewProc("VkKeyScanExW")
)

// asciiLayouts caches layoutIsASCII per layout handle.
var asciiLayouts sync.Map

// fallbackLayout caches the reference for the last non ASCII active layout,
// keeping GetKeyboardLayoutList off the hook path until the next switch.
var fallbackLayout atomic.Pointer[[2]uintptr]

// forcedLayout is the handle general.kb_layout_to_use forces, or 0 for auto.
// forcedUnmatched means the last value matched no installed layout.
var (
	forcedLayout    atomic.Uintptr
	forcedUnmatched atomic.Bool
)

// SetReferenceKeyboardLayout forces the punctuation layout by identifier, such
// as 00010409 for US Dvorak. "" restores auto. False when no installed layout
// matches, and auto applies.
func SetReferenceKeyboardLayout(layoutID string) bool {
	forcedLayout.Store(0)
	forcedUnmatched.Store(false)

	if layoutID == "" {
		return true
	}

	for layout, id := range installedLayoutIDs() {
		if strings.EqualFold(id, layoutID) {
			forcedLayout.Store(layout)

			return true
		}
	}

	forcedUnmatched.Store(true)

	return false
}

// referenceLayout returns the layout handle punctuation is named and parsed in.
func referenceLayout() uintptr {
	if forced := forcedLayout.Load(); forced != 0 {
		return forced
	}

	active := activeLayout()
	if layoutIsASCII(active) {
		return active
	}

	if last := fallbackLayout.Load(); last != nil && last[0] == active {
		return last[1]
	}

	reference := firstASCIILayout(active)
	fallbackLayout.Store(&[2]uintptr{active, reference})

	return reference
}

// forgetFallbackLayout drops the cached fallback and reports whether there was
// one. A failed lookup retries after this in case the cached layout unloaded.
func forgetFallbackLayout() bool {
	return fallbackLayout.Swap(nil) != nil
}

// firstASCIILayout returns the first installed layout whose letter row types
// ASCII, or active when none does.
func firstASCIILayout(active uintptr) uintptr {
	var layouts [maxKeyboardLayouts]uintptr

	count, _, _ := procGetKeyboardLayoutList.Call(
		uintptr(len(layouts)),
		uintptr(unsafe.Pointer(&layouts[0])),
	)
	for _, layout := range layouts[:count] {
		if layoutIsASCII(layout) {
			return layout
		}
	}

	return active
}

// activeLayout returns the foreground window thread's layout, since Neru's
// threads don't follow user switches. With no foreground window it uses the
// calling thread's.
func activeLayout() uintptr {
	var thread uintptr
	if hwnd := windows.GetForegroundWindow(); hwnd != 0 {
		thread, _, _ = procGetWindowThreadProcessID.Call(uintptr(hwnd), 0)
	}

	layout, _, _ := procGetKeyboardLayout.Call(thread)

	return layout
}

// layoutIsASCII reports whether every letter row key types printable ASCII,
// unshifted. Uses ToUnicodeEx since Russian keeps VK_Q on the key that types й.
func layoutIsASCII(layout uintptr) bool {
	if cached, ok := asciiLayouts.Load(layout); ok {
		ascii, _ := cached.(bool)

		return ascii
	}

	ascii := true

	var (
		state [256]byte
		buf   [4]uint16
	)

	for scan := uintptr(letterRowFirstScan); scan <= letterRowLastScan; scan++ {
		virtualKey, _, _ := procMapVirtualKeyExW.Call(scan, mapvkVscToVk, layout)

		written, _, _ := procToUnicodeEx.Call(
			virtualKey,
			scan,
			uintptr(unsafe.Pointer(&state[0])),
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(len(buf)),
			toUnicodeNoStateChange,
			layout,
		)
		if int32(written) != 1 || buf[0] <= 0x20 || buf[0] >= 0x7F {
			ascii = false

			break
		}
	}

	asciiLayouts.Store(layout, ascii)

	return ascii
}

// installedLayoutIDs maps installed layout handles to identifiers by decoding
// the handle. A primary layout's high word is the ID (0x0409 is 00000409). A
// variant's indexes registry Layout Id values (0xF002 is Layout Id 0002). An
// IME's ID is the whole handle.
func installedLayoutIDs() map[uintptr]string {
	var layouts [maxKeyboardLayouts]uintptr

	count, _, _ := procGetKeyboardLayoutList.Call(
		uintptr(len(layouts)),
		uintptr(unsafe.Pointer(&layouts[0])),
	)

	ids := make(map[uintptr]string, count)
	for _, layout := range layouts[:count] {
		if id := layoutID(layout); id != "" {
			ids[layout] = id
		}
	}

	return ids
}

func layoutID(layout uintptr) string {
	high := uint32(layout>>layoutHighWordShift) & loWordMask

	switch high & layoutKindMask {
	case layoutKindVariant:
		return variantLayoutID(high &^ layoutKindMask)
	case layoutKindIME:
		return fmt.Sprintf("%08X", uint32(layout))
	default:
		return fmt.Sprintf("%08X", high)
	}
}

// variantLayoutID finds the keyboard layout identifier whose registry Layout Id
// is registryID.
func variantLayoutID(registryID uint32) string {
	layouts, err := registry.OpenKey(
		registry.LOCAL_MACHINE,
		keyboardLayoutsKey,
		registry.ENUMERATE_SUB_KEYS,
	)
	if err != nil {
		return ""
	}
	defer func() { _ = layouts.Close() }()

	names, err := layouts.ReadSubKeyNames(-1)
	if err != nil {
		return ""
	}

	for _, name := range names {
		if layoutRegistryID(name) == registryID {
			return strings.ToUpper(name)
		}
	}

	return ""
}

// layoutRegistryID reads a layout's Layout Id value, or 0 if none.
func layoutRegistryID(name string) uint32 {
	layout, err := registry.OpenKey(
		registry.LOCAL_MACHINE,
		keyboardLayoutsKey+`\`+name,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return 0
	}
	defer func() { _ = layout.Close() }()

	value, _, err := layout.GetStringValue("Layout Id")
	if err != nil {
		return 0
	}

	id, err := strconv.ParseUint(value, 16, 32)
	if err != nil {
		return 0
	}

	return uint32(id)
}

// KeyboardLayouts returns installed layout identifiers (as kb_layout_to_use
// takes them), the reference layout, and whether kb_layout_to_use matched none.
func KeyboardLayouts() ([]string, string, bool) {
	ids := installedLayoutIDs()

	names := slices.Sorted(maps.Values(ids))

	return names, ids[referenceLayout()], forcedUnmatched.Load()
}

// layoutWatch holds the watcher SetReferenceLayoutChangeHandler starts.
var layoutWatch struct {
	mu   sync.Mutex
	stop chan struct{}
}

// SetReferenceLayoutChangeHandler calls handler when the reference layout
// changes. nil stops it. Punctuation hotkeys must re-register after a switch
// moves their character. Windows doesn't notify background processes, so this
// polls.
func SetReferenceLayoutChangeHandler(handler func()) {
	layoutWatch.mu.Lock()
	defer layoutWatch.mu.Unlock()

	if layoutWatch.stop != nil {
		close(layoutWatch.stop)
		layoutWatch.stop = nil
	}

	if handler == nil {
		return
	}

	layoutWatch.stop = make(chan struct{})

	// Read the start layout here so a switch right after return counts.
	go watchReferenceLayout(handler, referenceLayout(), layoutWatch.stop)
}

func watchReferenceLayout(handler func(), last uintptr, stop <-chan struct{}) {
	ticker := time.NewTicker(referenceLayoutPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			if current := referenceLayout(); current != last {
				last = current

				handler()
			}
		}
	}
}
