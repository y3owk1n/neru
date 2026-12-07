// Package windows implements ports.SystemPort over pure-Go Win32 bindings, no
// cgo: monitor enumeration, SendInput, the WH_KEYBOARD_LL hook, RegisterHotKey,
// DirectComposition and Direct2D overlays with a GDI layered window fallback,
// BitBlt screen capture, Windows.Media.Ocr over raw WinRT vtables, and dark
// mode via the registry. UI Automation lives in adapter/accessibility/native/windows.
//
// Thread-affine APIs (the keyboard hook, RegisterHotKey, SetWinEventHook,
// hidden message windows) each run in their own runtime.LockOSThread message
// loop. Never call them from an arbitrary goroutine.
//
// Stubs return derrors.CodeNotSupported. ports.WindowsCapabilities lists what
// works. This file is untagged so analysis resolves the package on every OS.
package windows
