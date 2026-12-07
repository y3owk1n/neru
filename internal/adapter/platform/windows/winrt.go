//go:build windows

package windows

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Generic WinRT plumbing via raw vtable calls, no CGO, like UI Automation in
// accessibility/native/windows: the apartment, activation factories, HSTRINGs
// and the IInspectable prefix.
//
// IIDs and vtable orders come from the SDK headers (mingw-w64's
// windows.media.ocr.h and friends). Each slot constant names its header method.

const (
	// roInitMultithreaded is RO_INIT_MULTITHREADED, the apartment the OCR
	// worker joins. Objects made there are agile, so one engine is cached per
	// process.
	roInitMultithreaded = 1

	// IInspectable vtable prefix: IUnknown's three slots, then GetIids,
	// GetRuntimeClassName and GetTrustLevel. Class methods start at
	// inspectableSlots.
	inspectableSlots = 6

	winrtQueryInterface = 0
	winrtRelease        = 2
)

var (
	combase = windows.NewLazySystemDLL("combase.dll")

	procRoInitialize              = combase.NewProc("RoInitialize")
	procRoGetActivationFactory    = combase.NewProc("RoGetActivationFactory")
	procWindowsCreateString       = combase.NewProc("WindowsCreateString")
	procWindowsDeleteString       = combase.NewProc("WindowsDeleteString")
	procWindowsGetStringRawBuffer = combase.NewProc("WindowsGetStringRawBuffer")
)

// errHRESULT is wrapped by every failed WinRT call, with the code formatted
// as the SDK spells it.
var errHRESULT = errors.New("WinRT call failed")

// mustGUID parses a braced SDK GUID string. It panics at package init on a
// typo.
func mustGUID(value string) windows.GUID {
	guid, err := windows.GUIDFromString(value)
	if err != nil {
		panic(fmt.Sprintf("invalid GUID %q: %v", value, err))
	}

	return guid
}

// hresultFailed reports whether hresult is a failure HRESULT (high bit set).
func hresultFailed(hresult uintptr) bool {
	return int32(hresult) < 0
}

// hresultError wraps errHRESULT with the failed call and its HRESULT.
func hresultError(what string, hresult uintptr) error {
	return fmt.Errorf("%s: %w with HRESULT 0x%08X", what, errHRESULT, uint32(hresult))
}

// winrtCall invokes vtable slot index on this and returns the HRESULT. The
// uintptrescapes directive keeps out params in args on the heap, so a stack
// move can't leave COM writing into the old frame.
//
//go:uintptrescapes
func winrtCall(this unsafe.Pointer, index int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(this)
	method := *(*uintptr)(unsafe.Add(vtbl, uintptr(index)*unsafe.Sizeof(uintptr(0))))

	full := make([]uintptr, 0, len(args)+1)
	full = append(full, uintptr(this))
	full = append(full, args...)

	ret, _, _ := syscall.SyscallN(method, full...)

	return ret
}

// winrtReleaseObject drops one reference. Nil is accepted so a defer can be
// registered before the object exists.
func winrtReleaseObject(this unsafe.Pointer) {
	if this != nil {
		winrtCall(this, winrtRelease)
	}
}

// winrtQuery asks this for another of its interfaces.
func winrtQuery(this unsafe.Pointer, iid *windows.GUID) (unsafe.Pointer, error) {
	var out unsafe.Pointer

	hresult := winrtCall(this, winrtQueryInterface,
		uintptr(unsafe.Pointer(iid)),
		uintptr(unsafe.Pointer(&out)),
	)
	if hresultFailed(hresult) || out == nil {
		return nil, hresultError("QueryInterface", hresult)
	}

	return out, nil
}

// hstring is a WinRT HSTRING handle. Zero is the empty string.
type hstring uintptr

// newHString allocates an HSTRING for s. The caller deletes it.
func newHString(s string) (hstring, error) {
	utf16, err := windows.UTF16FromString(s)
	if err != nil {
		return 0, err
	}

	var handle hstring

	// The length excludes the terminator UTF16FromString appends.
	hresult, _, _ := procWindowsCreateString.Call(
		uintptr(unsafe.Pointer(&utf16[0])),
		uintptr(len(utf16)-1),
		uintptr(unsafe.Pointer(&handle)),
	)
	if hresultFailed(hresult) {
		return 0, hresultError("WindowsCreateString", hresult)
	}

	return handle, nil
}

// String copies the HSTRING's text into a Go string. Call it before delete.
func (h hstring) String() string {
	if h == 0 {
		return ""
	}

	var length uint32

	ret, _, _ := procWindowsGetStringRawBuffer.Call(
		uintptr(h),
		uintptr(unsafe.Pointer(&length)),
	)
	if ret == 0 || length == 0 {
		return ""
	}

	// Read through the word's address to satisfy go vet's unsafeptr check,
	// as win32.go does.
	buffer := *(**uint16)(unsafe.Pointer(&ret))

	return windows.UTF16ToString(unsafe.Slice(buffer, length))
}

func (h hstring) delete() {
	if h != 0 {
		discardCall(procWindowsDeleteString.Call(uintptr(h)))
	}
}

// roInitialize joins the calling OS thread to the multithreaded apartment.
// S_OK and S_FALSE both mean success. RPC_E_CHANGED_MODE means another mode,
// which Neru's threads never use.
func roInitialize() error {
	hresult, _, _ := procRoInitialize.Call(roInitMultithreaded)
	if hresultFailed(hresult) {
		return hresultError("RoInitialize", hresult)
	}

	return nil
}

// activationFactory returns the interface iid of the activation factory for
// the runtime class className. The caller releases it.
func activationFactory(className string, iid *windows.GUID) (unsafe.Pointer, error) {
	name, err := newHString(className)
	if err != nil {
		return nil, err
	}
	defer name.delete()

	var factory unsafe.Pointer

	hresult, _, _ := procRoGetActivationFactory.Call(
		uintptr(name),
		uintptr(unsafe.Pointer(iid)),
		uintptr(unsafe.Pointer(&factory)),
	)
	if hresultFailed(hresult) || factory == nil {
		return nil, hresultError("RoGetActivationFactory("+className+")", hresult)
	}

	return factory, nil
}

// vectorView is the IVectorView<T> OCR returns for lines and words. The
// vtable is the same for every T: GetAt, get_Size, IndexOf, GetMany after
// IInspectable (windows.foundation.collections.h).
type vectorView struct{ ptr unsafe.Pointer }

const (
	vectorViewGetAt = inspectableSlots + iota
	vectorViewSize
)

// size is the element count.
func (v vectorView) size() (uint32, error) {
	var count uint32

	hresult := winrtCall(v.ptr, vectorViewSize, uintptr(unsafe.Pointer(&count)))
	if hresultFailed(hresult) {
		return 0, hresultError("IVectorView::get_Size", hresult)
	}

	return count, nil
}

// at returns element index, an object the caller releases.
func (v vectorView) at(index uint32) (unsafe.Pointer, error) {
	var item unsafe.Pointer

	hresult := winrtCall(v.ptr, vectorViewGetAt, uintptr(index), uintptr(unsafe.Pointer(&item)))
	if hresultFailed(hresult) || item == nil {
		return nil, hresultError("IVectorView::GetAt", hresult)
	}

	return item, nil
}
