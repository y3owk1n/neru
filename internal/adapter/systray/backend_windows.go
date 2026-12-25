//go:build windows

package systray

import "github.com/y3owk1n/neru/v2/internal/adapter/systray/windows"

// menuItem aliases the backend's menu item for the shared adapter.go.
type menuItem = windows.MenuItem

// Forwards to the backend's process-wide tray API.
var (
	setTitle        = windows.SetTitle
	setTemplateIcon = windows.SetTemplateIcon
	addMenuItem     = windows.AddMenuItem
	addSeparator    = windows.AddSeparator
)

// Run starts the tray event loop and blocks until Quit.
func Run(onReady, onExit func()) { windows.Run(onReady, onExit) }

// RunHeadless starts the tray without a visible icon.
func RunHeadless(onReady, onExit func()) { windows.RunHeadless(onReady, onExit) }

// Quit stops the tray event loop.
func Quit() { windows.Quit() }

// ResetForTesting clears the tray's process-wide state between tests.
func ResetForTesting() { windows.ResetForTesting() }
