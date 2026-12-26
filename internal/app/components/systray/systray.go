package systray

import (
	"context"
	"sync/atomic"

	"github.com/atotto/clipboard"
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform"
	"github.com/y3owk1n/neru/v2/internal/buildinfo"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// AppInterface is what the systray component needs from the app.
type AppInterface interface {
	ModeEnabled(mode domain.Mode) bool
	IsEnabled() bool
	SetEnabled(enabled bool)
	ToggleEnabled()
	ActivateMode(mode domain.Mode) error
	GetConfigPath() string
	ReloadConfig(ctx context.Context, configPath string) error
	// OnEnabledStateChanged subscribes to enabled state changes and returns the
	// subscription ID.
	OnEnabledStateChanged(callback func(bool)) uint64
	// OffEnabledStateChanged unsubscribes a callback by ID.
	OffEnabledStateChanged(id uint64)
	// Overlay screen share visibility
	IsOverlayHiddenForScreenShare() bool
	SetOverlayHiddenForScreenShare(hide bool)
	ToggleOverlayHiddenForScreenShare() bool
	OnScreenShareStateChanged(callback func(bool)) uint64
	OffScreenShareStateChanged(id uint64)
	// Scroll invert toggle
	IsScrollInverted() bool
	SetScrollInverted(inverted bool)
	ToggleScrollInvert() bool
	OnScrollInvertStateChanged(callback func(bool)) uint64
	OffScrollInvertStateChanged(id uint64)
	// Quit triggers a graceful shutdown of the application.
	Quit()
}

// Component encapsulates systray functionality.
type Component struct {
	app    AppInterface
	tray   ports.SystrayPort
	system ports.SystemPort
	logger *zap.Logger

	ctx    context.Context //nolint:containedctx // Used for proper goroutine cancellation
	cancel context.CancelFunc

	mAbout              ports.SystrayMenuItem
	mToggleDisable      ports.SystrayMenuItem
	mToggleEnable       ports.SystrayMenuItem
	mToggleScreenShare  ports.SystrayMenuItem
	mToggleScrollInvert ports.SystrayMenuItem
	mModes              ports.SystrayMenuItem
	mHints              ports.SystrayMenuItem
	mGrid               ports.SystrayMenuItem
	mRecursiveGrid      ports.SystrayMenuItem
	mBisect             ports.SystrayMenuItem
	mVim                ports.SystrayMenuItem
	modeItems           []modeItem
	mReloadConfig       ports.SystrayMenuItem
	mOpenConfig         ports.SystrayMenuItem
	mHelp               ports.SystrayMenuItem
	mSourceCode         ports.SystrayMenuItem
	mDocsConfig         ports.SystrayMenuItem
	mDocsCLI            ports.SystrayMenuItem
	mReportBug          ports.SystrayMenuItem
	mFeatureRequest     ports.SystrayMenuItem
	mDiscuss            ports.SystrayMenuItem
	mQuit               ports.SystrayMenuItem

	// Wake signals for the menu loop.
	configChangedSignal             chan struct{}
	stateUpdateSignal               chan struct{}
	screenShareUpdateSignal         chan struct{}
	scrollInvertUpdateSignal        chan struct{}
	chanClosed                      atomic.Bool
	enabledStateSubscriptionID      uint64
	screenShareStateSubscriptionID  uint64
	scrollInvertStateSubscriptionID uint64
}

// NewComponent creates a new systray component.
func NewComponent(
	app AppInterface,
	tray ports.SystrayPort,
	system ports.SystemPort,
	logger *zap.Logger,
) *Component {
	ctx, cancel := context.WithCancel(context.Background())
	component := &Component{
		app:                      app,
		tray:                     tray,
		system:                   system,
		logger:                   logger,
		ctx:                      ctx,
		cancel:                   cancel,
		configChangedSignal:      make(chan struct{}, 1),
		stateUpdateSignal:        make(chan struct{}, 1),
		screenShareUpdateSignal:  make(chan struct{}, 1),
		scrollInvertUpdateSignal: make(chan struct{}, 1),
	}

	component.enabledStateSubscriptionID = app.OnEnabledStateChanged(
		component.signalState(component.stateUpdateSignal))
	component.screenShareStateSubscriptionID = app.OnScreenShareStateChanged(
		component.signalState(component.screenShareUpdateSignal))
	component.scrollInvertStateSubscriptionID = app.OnScrollInvertStateChanged(
		component.signalState(component.scrollInvertUpdateSignal))

	return component
}

// OnReady sets up the systray menu when the systray is ready.
func (c *Component) OnReady() {
	c.mAbout = c.tray.AddMenuItem(aboutTitle())

	c.tray.AddSeparator()

	c.mModes = c.tray.AddMenuItem("Activate Modes")

	c.mHints = c.addModeItem(domain.ModeHints, "Hints")
	c.mGrid = c.addModeItem(domain.ModeGrid, "Grid")
	c.mRecursiveGrid = c.addModeItem(domain.ModeRecursiveGrid, "Recursive Grid")
	c.mBisect = c.addModeItem(domain.ModeBisect, "Bisect")
	c.mVim = c.addModeItem(domain.ModeVim, "Vim")
	c.updateModeItems()

	c.mToggleDisable = c.tray.AddMenuItem("Pause Neru")
	c.mToggleEnable = c.tray.AddMenuItem("Resume Neru")
	c.mToggleEnable.Hide()

	c.tray.AddSeparator()

	c.mToggleScreenShare = c.tray.AddMenuItem("Hide from Screen Share")
	if !config.HidesFromScreenShareHere() {
		c.mToggleScreenShare.Hide()
	}

	c.mToggleScrollInvert = c.tray.AddMenuItem("Invert Scroll")

	c.tray.AddSeparator()

	c.mOpenConfig = c.tray.AddMenuItem("Open Config")
	c.mOpenConfig.SetShortcut(",")
	c.mReloadConfig = c.tray.AddMenuItem("Reload Config")
	c.mReloadConfig.SetShortcut("r")

	c.tray.AddSeparator()

	c.mHelp = c.tray.AddMenuItem("Help")
	c.mDocsConfig = c.mHelp.AddSubMenuItem("Config Docs")
	c.mDocsCLI = c.mHelp.AddSubMenuItem("CLI Docs")
	c.mHelp.AddSeparator()
	c.mSourceCode = c.mHelp.AddSubMenuItem("Source Code")
	c.mFeatureRequest = c.mHelp.AddSubMenuItem("Request Feature")
	c.mReportBug = c.mHelp.AddSubMenuItem("Report Bug")
	c.mDiscuss = c.mHelp.AddSubMenuItem("Community Discussion")

	c.tray.AddSeparator()

	c.mQuit = c.tray.AddMenuItem("Quit Neru")
	c.mQuit.SetShortcut("q")

	// The icon is the title.
	c.tray.SetTitle("")

	c.updateMenuItems(c.app.IsEnabled())

	go c.handleEvents()
}

// OnExit tears down the component's goroutine and subscriptions. It doesn't
// call app.Cleanup(). The daemon host calls it later so code after the tray
// exits can still log.
func (c *Component) OnExit() {
	// Close the guard first so callbacks stop sending.
	c.chanClosed.Store(true)
	c.cancel()
	c.app.OffEnabledStateChanged(c.enabledStateSubscriptionID)
	c.app.OffScreenShareStateChanged(c.screenShareStateSubscriptionID)
	c.app.OffScrollInvertStateChanged(c.scrollInvertStateSubscriptionID)
}

// Close tears down the component the same way OnExit does. Startup calls it
// when initialization fails.
func (c *Component) Close() {
	c.OnExit()
}

// ConfigChanged tells the menu loop to update the mode items for a newly
// applied configuration.
func (c *Component) ConfigChanged() {
	c.wake(c.configChangedSignal)
}

// signalState returns a callback that wakes the menu loop and ignores the
// value. Values can arrive out of order, so the loop reads the current state
// from the app.
func (c *Component) signalState(signal chan struct{}) func(bool) {
	return func(bool) {
		c.wake(signal)
	}
}

// wake signals the menu loop without blocking. Once the component is closed it
// does nothing.
func (c *Component) wake(signal chan struct{}) {
	if c.chanClosed.Load() {
		return
	}

	select {
	case signal <- struct{}{}:
	default:
		// Already pending.
	}
}

// modeItem is a mode entry in the Activate Modes submenu.
type modeItem struct {
	mode  domain.Mode
	label string
	item  ports.SystrayMenuItem
}

// addModeItem appends a mode entry to the Activate Modes submenu.
func (c *Component) addModeItem(mode domain.Mode, label string) ports.SystrayMenuItem {
	item := c.mModes.AddSubMenuItem(label)
	c.modeItems = append(c.modeItems, modeItem{mode: mode, label: label, item: item})

	return item
}

// updateModeItems enables each mode item the current configuration enables
// and greys out the rest.
func (c *Component) updateModeItems() {
	for _, entry := range c.modeItems {
		if c.app.ModeEnabled(entry.mode) {
			entry.item.SetTitle(entry.label)
			entry.item.Enable()
		} else {
			entry.item.SetTitle(entry.label + ": Disabled")
			entry.item.Disable()
		}
	}
}

// updateMenuItems updates the menu for the enabled state and greys out the
// modes submenu while paused.
func (c *Component) updateMenuItems(enabled bool) {
	iconBytes, isTemplate := trayIconFor(enabled)
	c.tray.SetIcon(iconBytes, isTemplate)

	if enabled {
		c.mToggleDisable.Show()
		c.mToggleEnable.Hide()
		c.mModes.Enable()
	} else {
		c.mToggleDisable.Hide()
		c.mToggleEnable.Show()
		c.mModes.Disable()
	}
}

// handleEvents handles systray menu item events.
func (c *Component) handleEvents() {
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-c.mAbout.Clicked():
			c.handleAbout()
		case <-c.mToggleDisable.Clicked():
			c.handleToggleEnable()
		case <-c.mToggleEnable.Clicked():
			c.handleToggleEnable()
		case <-c.mHints.Clicked():
			c.handleActivateMode(domain.ModeHints)
		case <-c.mGrid.Clicked():
			c.handleActivateMode(domain.ModeGrid)
		case <-c.mRecursiveGrid.Clicked():
			c.handleActivateMode(domain.ModeRecursiveGrid)
		case <-c.mBisect.Clicked():
			c.handleActivateMode(domain.ModeBisect)
		case <-c.mVim.Clicked():
			c.handleActivateMode(domain.ModeVim)
		case <-c.mReloadConfig.Clicked():
			c.handleReloadConfig()
		case <-c.mOpenConfig.Clicked():
			go c.handleOpenConfig()
		case <-c.mSourceCode.Clicked():
			c.openLink("repository", "https://github.com/y3owk1n/neru")
		case <-c.mDocsConfig.Clicked():
			c.openLink("configuration_docs",
				buildinfo.DocsURL("docs/reference/configuration.md", buildinfo.Version))
		case <-c.mDocsCLI.Clicked():
			c.openLink("cli_docs", buildinfo.DocsURL("docs/reference/cli.md", buildinfo.Version))
		case <-c.mFeatureRequest.Clicked():
			c.openLink("feature_request",
				"https://github.com/y3owk1n/neru/issues/new?template=feature_request.yml")
		case <-c.mReportBug.Clicked():
			c.openLink("bug_report",
				"https://github.com/y3owk1n/neru/issues/new?template=bug_report.yml")
		case <-c.mDiscuss.Clicked():
			c.openLink("discussions", "https://github.com/y3owk1n/neru/discussions")
		case <-c.mToggleScreenShare.Clicked():
			c.handleToggleScreenShare()
		case <-c.mToggleScrollInvert.Clicked():
			c.handleToggleScrollInvert()
		case <-c.mQuit.Clicked():
			c.app.Quit()

			return
		case <-c.configChangedSignal:
			c.updateModeItems()
		case <-c.stateUpdateSignal:
			c.updateMenuItems(c.app.IsEnabled())
		case <-c.screenShareUpdateSignal:
			c.updateScreenShareMenuItem(c.app.IsOverlayHiddenForScreenShare())
		case <-c.scrollInvertUpdateSignal:
			c.updateScrollInvertMenuItem(c.app.IsScrollInverted())
		}
	}
}

// handleAbout shows the About panel, or copies the version where there is none.
func (c *Component) handleAbout() {
	err := c.tray.ShowAbout(buildinfo.Version)
	if derrors.IsNotSupported(err) {
		c.handleVersionCopy()
	}
}

// handleVersionCopy copies the version to clipboard.
func (c *Component) handleVersionCopy() {
	writeToClipboardErr := clipboard.WriteAll(buildinfo.Version)
	if writeToClipboardErr != nil {
		c.logger.Error("Failed to copy version to clipboard", zap.Error(writeToClipboardErr))
	} else {
		c.notify("Version copied to clipboard")
	}
}

// notify shows a notification off the menu loop and logs a failure (Linux
// without a notification daemon). On Linux it's a session bus round trip that
// would block later clicks, Quit included. The message is UI text and is never
// logged (root AGENTS.md, Conventions).
func (c *Component) notify(message string) {
	if c.system == nil {
		return
	}

	go func() {
		err := c.system.ShowNotification(c.ctx, "Neru", message)
		if err != nil {
			c.logger.Warn("Could not show a tray notification", zap.Error(err))
		}
	}()
}

// handleToggleEnable toggles the enabled state of the application.
func (c *Component) handleToggleEnable() {
	// The callback updates the menu.
	c.app.ToggleEnabled()
}

// openLink opens url in the default browser off the menu loop. name labels the
// link in the failure log.
func (c *Component) openLink(name, url string) {
	go func() {
		err := platform.OpenExternal(c.ctx, url)
		if err != nil {
			c.logger.Error("Failed to open link", zap.String("link", name), zap.Error(err))
		}
	}()
}

// handleOpenConfig opens the configuration file in the default editor.
func (c *Component) handleOpenConfig() {
	configPath := c.app.GetConfigPath()
	if configPath == "" {
		return
	}

	err := platform.OpenExternal(c.ctx, configPath)
	if err != nil {
		c.logger.Error("Failed to open config file", zap.Error(err))
	}
}

// handleActivateMode activates mode and notifies why it refused. Secure
// input is skipped since the mode handler already notifies for it.
func (c *Component) handleActivateMode(mode domain.Mode) {
	err := c.app.ActivateMode(mode)
	if err != nil && !derrors.IsCode(err, derrors.CodeSecureInputEnabled) {
		c.notify(derrors.Message(err))
	}
}

// handleReloadConfig reloads the config from disk and notifies on success. The
// loader already alerts on failure.
func (c *Component) handleReloadConfig() {
	configPath := c.app.GetConfigPath()

	reloadConfigErr := c.app.ReloadConfig(c.ctx, configPath)
	if reloadConfigErr != nil {
		c.logger.Warn("Failed to reload config from systray", zap.Error(reloadConfigErr))

		return
	}

	c.notify("Config reloaded")
}

// handleToggleScreenShare toggles the overlay visibility in screen sharing.
func (c *Component) handleToggleScreenShare() {
	// The callback updates the menu item.
	newState := c.app.ToggleOverlayHiddenForScreenShare()

	status := "visible"
	if newState {
		status = "hidden"
	}

	c.notify("Screen share visibility: " + status)
}

// updateScreenShareMenuItem checks the screen share item while the overlay is hidden.
func (c *Component) updateScreenShareMenuItem(hidden bool) {
	if hidden {
		c.mToggleScreenShare.Check()
	} else {
		c.mToggleScreenShare.Uncheck()
	}
}

// handleToggleScrollInvert toggles the scroll direction inversion.
func (c *Component) handleToggleScrollInvert() {
	// The callback updates the menu item.
	newState := c.app.ToggleScrollInvert()

	status := "off"
	if newState {
		status = "on"
	}

	c.notify("Scroll invert: " + status)
}

// updateScrollInvertMenuItem checks the scroll invert item while scrolling is inverted.
func (c *Component) updateScrollInvertMenuItem(inverted bool) {
	if inverted {
		c.mToggleScrollInvert.Check()
	} else {
		c.mToggleScrollInvert.Uncheck()
	}
}
