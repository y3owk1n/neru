package app

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/ports"
)

// Option is a functional option for configuring an App instance.
type Option func(*App) error

// WithConfig sets the configuration. Nil means the defaults.
func WithConfig(cfg *config.Config) Option {
	return func(a *App) error {
		a.config = cfg

		return nil
	}
}

// WithWrittenConfig sets the config as written, before derived values (see
// [config.LoadResult.Written]). `neru config set` applies changes to it so
// derived values follow. Optional. Without it, derives can't re-infer.
func WithWrittenConfig(cfg *config.Config) Option {
	return func(a *App) error {
		a.writtenConfig = cfg

		return nil
	}
}

// WithConfigWarnings passes warnings from the launch load, logged once the
// logger exists (ADR 0002). Reload warnings go through the config service.
func WithConfigWarnings(warnings []string) Option {
	return func(a *App) error {
		a.configWarnings = warnings

		return nil
	}
}

// WithConfigPath sets the configuration file path.
func WithConfigPath(path string) Option {
	return func(a *App) error {
		a.ConfigPath = path

		return nil
	}
}

// WithLogger sets the application logger.
func WithLogger(logger *zap.Logger) Option {
	return func(a *App) error {
		// Nil makes New build the default.
		a.logger = logger

		return nil
	}
}

// WithEventTap sets the event tap. Nil builds the platform one at startup.
func WithEventTap(eventTap ports.EventTapPort) Option {
	return func(a *App) error {
		a.eventTap = eventTap

		return nil
	}
}

// WithIPCServer sets the IPC server. Nil builds the default at startup.
func WithIPCServer(ipcServer ports.IPCPort) Option {
	return func(a *App) error {
		a.ipcServer = ipcServer

		return nil
	}
}

// WithOverlayPort sets the overlay port. When set, no native overlay backend
// is built. Unset, startup builds the platform one.
func WithOverlayPort(overlayPort ports.OverlayPort) Option {
	return func(a *App) error {
		a.overlayPort = overlayPort

		return nil
	}
}

// WithWatcher sets the app watcher. Nil builds the platform one at startup.
func WithWatcher(watcher Watcher) Option {
	return func(a *App) error {
		a.appWatcher = watcher

		return nil
	}
}

// WithHotkeyService sets the hotkey service. Nil builds the platform one at
// startup.
func WithHotkeyService(hotkeyService HotkeyService) Option {
	return func(a *App) error {
		a.hotkeyManager = hotkeyService

		return nil
	}
}

// WithAccessibility sets the accessibility port. Nil builds the platform one
// at startup.
func WithAccessibility(accessibility ports.AccessibilityPort) Option {
	return func(a *App) error {
		a.accessibility = accessibility

		return nil
	}
}

// WithVisionPort sets the vision port the vision, contour and segment hint
// strategies use. Nil builds the platform one at startup.
func WithVisionPort(vision ports.VisionPort) Option {
	return func(a *App) error {
		a.vision = vision

		return nil
	}
}

// WithLinesHelper sets the hidden command that reads text lines in a
// separate process. Without it they're read in the daemon, where a model
// compile stalls other reads for seconds.
func WithLinesHelper(command string) Option {
	return func(a *App) error {
		a.linesHelper = command

		return nil
	}
}

// WithMouse sets the port clicks and scrolls are injected through. Nil builds
// the platform one at startup.
func WithMouse(mouse ports.MousePort) Option {
	return func(a *App) error {
		a.mouse = mouse

		return nil
	}
}

// WithKeyFeed sets the port that types keys into the focused app. Nil builds
// the platform one at startup.
func WithKeyFeed(keyFeed ports.KeyFeedPort) Option {
	return func(a *App) error {
		a.keyFeed = keyFeed

		return nil
	}
}

// WithSystemPort sets the system port. Nil builds the platform one at
// startup.
func WithSystemPort(systemPort ports.SystemPort) Option {
	return func(a *App) error {
		a.systemPort = systemPort

		return nil
	}
}

// WithSystrayPort sets the tray the systray menu is built on. Nil keeps the
// platform tray.
func WithSystrayPort(systrayPort ports.SystrayPort) Option {
	return func(a *App) error {
		a.systrayPort = systrayPort

		return nil
	}
}

// WithClipboard sets the clipboard. Nil builds the platform one at startup.
func WithClipboard(clipboard ports.ClipboardPort) Option {
	return func(a *App) error {
		a.clipboard = clipboard

		return nil
	}
}
