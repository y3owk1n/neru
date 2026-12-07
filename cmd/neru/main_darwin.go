//go:build darwin

package main

import (
	"runtime"

	visionAdapter "github.com/y3owk1n/neru/internal/adapter/vision"
	"github.com/y3owk1n/neru/internal/cli"
)

// main locks the OS thread and starts the CLI.
func main() {
	// Cocoa needs every UI call on this thread. Lock before any goroutine
	// starts.
	runtime.LockOSThread()

	cli.LaunchFunc = LaunchDaemon
	cli.ReadTextLinesFunc = visionAdapter.ServeTextLines

	cli.Execute()
}
