//go:build integration && windows

package windows

import (
	"runtime"
	"slices"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

// Real Win32 test for the reference layout. With a non-Latin layout active in
// the foreground window, punctuation must still name and parse as the ASCII it
// types on the user's Latin layout.

const (
	// Keyboard layout identifiers, as LoadKeyboardLayout takes them.
	klidUS        = "00000409"
	klidGerman    = "00000407"
	klidRussian   = "00000419"
	klidHungarian = "0000040E"
	klidSpanish   = "0000040A"

	// klfNoTellShell keeps the test layout out of the user's language bar.
	klfNoTellShell = 0x80
)

var (
	procActivateKeyboardLayout = user32.NewProc("ActivateKeyboardLayout")
	procLoadKeyboardLayoutW    = user32.NewProc("LoadKeyboardLayoutW")
	procUnloadKeyboardLayout   = user32.NewProc("UnloadKeyboardLayout")
)

func TestKeyNameFromVirtualKey_NonLatinLayout(t *testing.T) {
	// activeLayout asks the foreground window's thread, so the window and the
	// layout switch share this one.
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()

	newForegroundTestWindow(t)

	loadTestKeyboardLayout(t, klidUS)
	russian := loadTestKeyboardLayout(t, klidRussian)

	previous, _, _ := procActivateKeyboardLayout.Call(russian, 0)
	t.Cleanup(func() { discardCall(procActivateKeyboardLayout.Call(previous, 0)) })

	if activeLayout() != russian {
		t.Skip("skipping: the session did not make Russian the foreground window's layout")
	}

	if got := KeyNameFromVirtualKey('Q'); got != "q" {
		t.Fatalf("KeyNameFromVirtualKey(VK_Q) with Russian active = %q, want %q", got, "q")
	}

	for _, name := range []string{"`", "/", ";", "[", "'"} {
		virtualKey, ok := nameToVirtualKey(name)
		if !ok {
			t.Fatalf("nameToVirtualKey(%q) with Russian active found no key", name)
		}

		if got := KeyNameFromVirtualKey(virtualKey); got != name {
			t.Fatalf("with Russian active, %q parses to %#x, which names as %q",
				name, virtualKey, got)
		}
	}
}

func TestKeyNameFromVirtualKey_AccentedLayout(t *testing.T) {
	loadTestKeyboardLayout(t, klidHungarian)

	t.Cleanup(func() { SetReferenceKeyboardLayout("") })

	if !SetReferenceKeyboardLayout(klidHungarian) {
		t.Fatal("SetReferenceKeyboardLayout found no Hungarian layout")
	}

	// Hungarian types these on VK_OEM keys. Each key needs this name and must
	// parse back to the same key. A key with no name goes to the app.
	for name, virtualKey := range map[string]uint32{
		"é": 0xBA, "ó": 0xBB, "ü": 0xBF, "ö": 0xC0,
		"ő": 0xDB, "ű": 0xDC, "ú": 0xDD, "á": 0xDE, "í": 0xE2,
	} {
		if got := KeyNameFromVirtualKey(virtualKey); got != name {
			t.Errorf("KeyNameFromVirtualKey(%#x) = %q, want %q", virtualKey, got, name)
		}

		if got, ok := nameToVirtualKey(name); !ok || got != virtualKey {
			t.Errorf("nameToVirtualKey(%q) = %#x, %v, want %#x", name, got, ok, virtualKey)
		}
	}
}

func TestFeedVirtualKey_ReferenceLayoutSymbol(t *testing.T) {
	loadTestKeyboardLayout(t, klidSpanish)

	t.Cleanup(func() { SetReferenceKeyboardLayout("") })

	if !SetReferenceKeyboardLayout(klidSpanish) {
		t.Fatal("SetReferenceKeyboardLayout found no Spanish layout")
	}

	// ¡ is a symbol, so the feed does not parse it as a letter. It must still
	// type with the key named ¡.
	const vkOEM6 = 0xDD

	if got := KeyNameFromVirtualKey(vkOEM6); got != "¡" {
		t.Fatalf("KeyNameFromVirtualKey(VK_OEM_6) on Spanish = %q, want ¡", got)
	}

	virtualKey, modifiers, ok := feedVirtualKey("¡")
	if !ok || virtualKey != vkOEM6 || modifiers != 0 {
		t.Fatalf("feedVirtualKey(¡) = %#x, %v, %v, want VK_OEM_6 with no modifiers",
			virtualKey, modifiers, ok)
	}
}

// loadTestKeyboardLayout loads the layout and returns its handle, unloading it
// afterwards unless the user already had it installed.
func loadTestKeyboardLayout(t *testing.T, klid string) uintptr {
	t.Helper()

	name, err := windows.UTF16PtrFromString(klid)
	if err != nil {
		t.Fatalf("UTF16PtrFromString(%q): %v", klid, err)
	}

	installed := installedKeyboardLayouts()

	layout, _, err := procLoadKeyboardLayoutW.Call(uintptr(unsafe.Pointer(name)), klfNoTellShell)
	if layout == 0 {
		t.Skipf("skipping: LoadKeyboardLayoutW(%s): %v", klid, err)
	}

	if !slices.Contains(installed, layout) {
		t.Cleanup(func() { discardCall(procUnloadKeyboardLayout.Call(layout)) })
	}

	return layout
}

func installedKeyboardLayouts() []uintptr {
	layouts := make([]uintptr, maxKeyboardLayouts)

	count, _, _ := procGetKeyboardLayoutList.Call(
		uintptr(len(layouts)),
		uintptr(unsafe.Pointer(&layouts[0])),
	)

	return layouts[:count]
}

// klidUSDvorak is a variant layout. Its handle holds a registry Layout Id
// in place of the identifier.
const klidUSDvorak = "00010409"

func TestSetReferenceKeyboardLayout_ByID(t *testing.T) {
	russian := loadTestKeyboardLayout(t, klidRussian)
	dvorak := loadTestKeyboardLayout(t, klidUSDvorak)

	t.Cleanup(func() { SetReferenceKeyboardLayout("") })

	for _, test := range []struct {
		klid   string
		layout uintptr
	}{
		{klid: klidRussian, layout: russian},
		{klid: klidUSDvorak, layout: dvorak},
	} {
		if !SetReferenceKeyboardLayout(test.klid) {
			t.Fatalf("SetReferenceKeyboardLayout(%s) found no installed layout", test.klid)
		}

		if got := referenceLayout(); got != test.layout {
			t.Fatalf("forcing %s: reference layout %#x, want %#x", test.klid, got, test.layout)
		}

		names, reference, unmatched := KeyboardLayouts()
		if !slices.Contains(names, test.klid) || reference != test.klid || unmatched {
			t.Fatalf(
				"forcing %s: KeyboardLayouts() = %v, %q, unmatched %v",
				test.klid,
				names,
				reference,
				unmatched,
			)
		}
	}

	if SetReferenceKeyboardLayout("0000FFFF") {
		t.Fatal("SetReferenceKeyboardLayout accepted an identifier no installed layout has")
	}

	if forcedLayout.Load() != 0 {
		t.Fatal("a refused identifier left a layout forced")
	}

	if _, _, unmatched := KeyboardLayouts(); !unmatched {
		t.Fatal("KeyboardLayouts does not report the refused identifier as unmatched")
	}
}

// TestSetReferenceLayoutChangeHandler_OnChange is for
// #1713.
func TestSetReferenceLayoutChangeHandler_OnChange(t *testing.T) {
	loadTestKeyboardLayout(t, klidRussian)

	t.Cleanup(func() {
		SetReferenceLayoutChangeHandler(nil)
		SetReferenceKeyboardLayout("")
	})

	changed := make(chan struct{}, 1)

	SetReferenceLayoutChangeHandler(func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	})

	if !SetReferenceKeyboardLayout(klidRussian) {
		t.Fatal("SetReferenceKeyboardLayout found no Russian layout")
	}

	select {
	case <-changed:
	case <-time.After(3 * referenceLayoutPollInterval):
		t.Fatal("the reference layout changed but the handler was not called")
	}
}

func TestTypedTextOn(t *testing.T) {
	usLayout := loadTestKeyboardLayout(t, klidUS)
	germanLayout := loadTestKeyboardLayout(t, klidGerman)

	const (
		vkOEM1 = 0xBA // ü on German
		vkOEM5 = 0xDC // ^ on German, a dead key
	)

	tests := []struct {
		name     string
		layout   uintptr
		key      uint32
		shift    bool
		capsLock bool
		want     string
	}{
		{"us shift 2", usLayout, '2', true, false, "@"},
		{"german shift 2", germanLayout, '2', true, false, `"`},
		{"german u umlaut", germanLayout, vkOEM1, true, false, "Ü"},
		{"caps lock letter", usLayout, 'A', false, true, "A"},
		{"space", usLayout, vkSpace, false, false, ""},
		{"dead key", germanLayout, vkOEM5, false, false, ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := typedTextOn(
				test.layout,
				test.key,
				test.shift,
				test.capsLock,
			); got != test.want {
				t.Errorf("typedTextOn = %q, want %q", got, test.want)
			}
		})
	}
}

func TestKeyNameFromVirtualKey_DeadKey(t *testing.T) {
	loadTestKeyboardLayout(t, klidGerman)

	t.Cleanup(func() { SetReferenceKeyboardLayout("") })

	if !SetReferenceKeyboardLayout(klidGerman) {
		t.Fatal("SetReferenceKeyboardLayout found no German layout")
	}

	// A dead key is named by its accent, so a mode keeps it from the app.
	for name, virtualKey := range map[string]uint32{"^": 0xDC, "´": 0xDD} {
		if got := KeyNameFromVirtualKey(virtualKey); got != name {
			t.Errorf("KeyNameFromVirtualKey(%#x) = %q, want %q", virtualKey, got, name)
		}

		if got, ok := nameToVirtualKey(name); !ok || got != virtualKey {
			t.Errorf("nameToVirtualKey(%q) = %#x, %v, want %#x", name, got, ok, virtualKey)
		}
	}

	// Vim feeds it back on the same key, with no modifier, so the app composes.
	// ^ is ASCII and takes its own key only while German is also active.
	fed, modifiers, ok := feedVirtualKey("´")
	if !ok || fed != 0xDD || modifiers != 0 {
		t.Errorf("feedVirtualKey(%q) = %#x, %v, %v, want 0xdd with no modifiers",
			"´", fed, modifiers, ok)
	}
}

func TestFeedVirtualKey_ActiveLayoutDeadKey(t *testing.T) {
	// activeLayout asks the foreground window's thread, so the window and the
	// layout switch share this one.
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()

	newForegroundTestWindow(t)

	usLayout := loadTestKeyboardLayout(t, klidUS)
	german := loadTestKeyboardLayout(t, klidGerman)

	previous, _, _ := procActivateKeyboardLayout.Call(german, 0)
	t.Cleanup(func() { discardCall(procActivateKeyboardLayout.Call(previous, 0)) })

	if activeLayout() != german {
		t.Skip("skipping: the session did not make German the foreground window's layout")
	}

	// Feed from a thread on US, as the daemon's thread can be. ^ must still
	// type with German's dead key, not Shift+6. The goroutine exits locked, so
	// Go ends its thread.
	const vkOEM5 = 0xDC

	var (
		virtualKey uint16
		modifiers  action.Modifiers
		found      bool
	)

	done := make(chan struct{})

	go func() {
		runtime.LockOSThread()

		discardCall(procActivateKeyboardLayout.Call(usLayout, 0))

		virtualKey, modifiers, found = feedVirtualKey("^")

		close(done)
	}()

	<-done

	if !found || virtualKey != vkOEM5 || modifiers != 0 {
		t.Fatalf("feedVirtualKey(^) = %#x, %v, %v, want VK_OEM_5 with no modifiers",
			virtualKey, modifiers, found)
	}
}
