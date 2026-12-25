//go:build linux

package systray

import "github.com/y3owk1n/neru/v2/internal/adapter/systray/linux"

// menuItem aliases the backend's menu item for the shared adapter.go.
type menuItem = linux.MenuItem

// Forwards to the backend's process-wide tray API.
var (
	setTitle        = linux.SetTitle
	setTemplateIcon = linux.SetTemplateIcon
	addMenuItem     = linux.AddMenuItem
	addSeparator    = linux.AddSeparator
)

// Run starts the tray event loop and blocks until Quit.
func Run(onReady, onExit func()) { linux.Run(onReady, onExit) }

// RunHeadless starts the tray without a visible icon.
func RunHeadless(onReady, onExit func()) { linux.RunHeadless(onReady, onExit) }

// Quit stops the tray event loop.
func Quit() { linux.Quit() }

// ResetForTesting clears the tray's process-wide state between tests.
func ResetForTesting() { linux.ResetForTesting() }
