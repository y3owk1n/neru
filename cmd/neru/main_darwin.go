//go:build darwin

package main

import (
	"runtime"

	"github.com/y3owk1n/neru/v2/internal/cli"
)

// main locks the OS thread and starts the CLI.
func main() {
	// Cocoa needs every UI call on this thread. Lock before any goroutine
	// starts.
	runtime.LockOSThread()

	cli.LaunchFunc = LaunchDaemon

	cli.Execute()
}
