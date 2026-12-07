//go:build windows

package cli

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32                  = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
	procFreeConsole           = kernel32.NewProc("FreeConsole")
)

// consoleProcessCount returns how many processes share this console, or zero
// with no console. neru.exe is a console app, and the Windows shell allocates
// a console when it starts it. Only Neru is attached to that console. A
// terminal's console also has the shell attached.
func consoleProcessCount() uintptr {
	// Two slots tell "only us" from "more". The call returns the true total
	// even when the buffer is too small.
	var pids [2]uint32

	count, _, _ := procGetConsoleProcessList.Call(
		uintptr(unsafe.Pointer(&pids[0])),
		uintptr(len(pids)),
	)

	return count
}

// startedByShell reports whether the Windows shell started Neru. Then Neru is
// alone on its console, or has none because a parent started it detached.
func startedByShell() bool {
	return consoleProcessCount() <= 1
}

// ownsConsole reports whether the console belongs to this process alone.
func ownsConsole() bool {
	return consoleProcessCount() == 1
}

// detachConsoleIfOwned frees a console Windows allocated for this process, so
// the daemon leaves no stray window. A terminal's console is left alone so
// `neru launch` keeps printing there.
func detachConsoleIfOwned() {
	if !ownsConsole() {
		return
	}

	if ret, _, _ := procFreeConsole.Call(); ret == 0 {
		return
	}

	// Point the dead console's handles at NUL so later writes don't fail.
	devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return
	}

	os.Stdin = devNull
	os.Stdout = devNull
	os.Stderr = devNull
}
