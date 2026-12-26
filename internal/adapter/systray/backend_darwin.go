//go:build darwin

package systray

import "github.com/y3owk1n/neru/v2/internal/adapter/systray/darwin"

// menuItem aliases the backend's menu item for the shared adapter.go.
type menuItem = darwin.MenuItem

// Forwards to the backend's process-wide tray API.
var (
	setTitle        = darwin.SetTitle
	setTemplateIcon = darwin.SetTemplateIcon
	addMenuItem     = darwin.AddMenuItem
	addSeparator    = darwin.AddSeparator
	setShortcut     = (*menuItem).SetShortcut
)

func showAbout(version string) error {
	darwin.ShowAbout(version)

	return nil
}

// Run starts the tray event loop and blocks until Quit.
func Run(onReady, onExit func()) { darwin.Run(onReady, onExit) }

// RunHeadless starts the tray without a visible icon.
func RunHeadless(onReady, onExit func()) { darwin.RunHeadless(onReady, onExit) }

// Quit stops the tray event loop.
func Quit() { darwin.Quit() }

// ResetForTesting clears the tray's process-wide state between tests.
func ResetForTesting() { darwin.ResetForTesting() }
