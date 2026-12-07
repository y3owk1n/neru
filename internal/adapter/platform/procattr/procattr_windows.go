//go:build windows

package procattr

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// HideConsole sets CREATE_NO_WINDOW so a console child gets no console window
// or console handle. Standard handles and pipes still work. GUI programs
// ignore the flag.
//
// HideWindow stays unset. Its SW_HIDE would reach a GUI app the child
// launches and hide it.
func HideConsole(command *exec.Cmd) {
	if command.SysProcAttr == nil {
		command.SysProcAttr = &syscall.SysProcAttr{}
	}

	command.SysProcAttr.CreationFlags |= windows.CREATE_NO_WINDOW
}
