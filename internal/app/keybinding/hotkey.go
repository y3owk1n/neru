package keybinding

import (
	"context"
	"sync"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/heldmotion"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// ModeBindings reports what the active mode does with a key, and clears
// modifiers left held by the hotkey that opened it. Declared at the consumer
// so this package doesn't import internal/app.
type ModeBindings interface {
	// ModeHotkeyOverride returns the actions the active mode binds to key, and
	// whether it binds it.
	ModeHotkeyOverride(key string) ([]string, bool)
	// SuppressModifiersForHotkey keeps held modifiers from leaking into the
	// mode a hotkey just opened.
	SuppressModifiersForHotkey(mods action.Modifiers)
}

// EnabledState is the app state that decides whether hotkeys are registered.
type EnabledState interface {
	IsEnabled() bool
	HotkeysRegistered() bool
	SetHotkeysRegistered(registered bool)
	SetHotkeyCounts(taken, requested int)
}

// FocusedApp reports the frontmost app, which picks the per-app hotkey table.
type FocusedApp interface {
	FocusedAppBundleID(ctx context.Context) (string, error)
}

// Deps collects what binding hotkeys needs.
type Deps struct {
	// Manager is the platform hotkey backend.
	Manager ports.HotkeyPort
	// Modes resolves per-mode overrides. Nil means every key uses its global
	// binding.
	Modes ModeBindings
	// State gates registration on the daemon being enabled.
	State EnabledState
	// FocusedApp selects the per-app table. Nil means always global.
	FocusedApp FocusedApp
	// Config reads the live config, so a reload applies on the next
	// registration.
	Config func() *config.Config
	// RunSequence executes a binding's steps. It is the sequence executor's
	// RunAndForget, since hotkeys report no outcome.
	RunSequence func(source string, steps []string)
	// PublishRegisteredHotkeys reports the chords the backend accepted, each
	// time the table is rebuilt. May be nil.
	//
	// The macOS tap and Windows hook pass a registered chord through to its
	// owner. A refused chord has no owner, so passing it through would drop it.
	// Only registration knows which chords were refused.
	PublishRegisteredHotkeys func(keys []string)
	// Context bounds held key repeat, so shutdown stops a repeating key.
	Context func() context.Context
	// Motion is the binder's group in the held key glide controller. Nil
	// leaves held move_mouse_relative on the repeat path.
	Motion *heldmotion.Group

	Logger *zap.Logger
}

// Binder registers hotkeys and runs the held key repeat loop. Each repeating
// key is a goroutine the event tap thread must be able to cancel.
type Binder struct {
	hotkeyManager     ports.HotkeyPort
	modes             ModeBindings
	appState          EnabledState
	actionService     FocusedApp
	configSnapshot    func() *config.Config
	runActionSequence func(source string, steps []string)
	publishRegistered func(keys []string)
	ctx               func() context.Context
	motion            *heldmotion.Group
	logger            *zap.Logger

	// hotkeyRepeatMu protects hotkeyRepeatCancels.
	hotkeyRepeatMu      sync.Mutex
	hotkeyRepeatCancels map[string]context.CancelFunc

	// hotkeyRegistrationMu serializes registration from focus changes, config
	// reloads and the systray.
	hotkeyRegistrationMu  sync.Mutex
	currentHotkeyBundleID string
	// closed is set by Close and refuses later registrations. Guarded by
	// hotkeyRegistrationMu.
	closed bool
}

// New creates a hotkey binder. A nil logger is replaced with a no-op.
func New(deps Deps) *Binder {
	logger := deps.Logger
	if logger == nil {
		logger = zap.NewNop()
	}

	return &Binder{
		hotkeyManager:       deps.Manager,
		modes:               deps.Modes,
		appState:            deps.State,
		actionService:       deps.FocusedApp,
		configSnapshot:      deps.Config,
		runActionSequence:   deps.RunSequence,
		publishRegistered:   deps.PublishRegisteredHotkeys,
		motion:              deps.Motion,
		ctx:                 deps.Context,
		logger:              logger.Named("app.hotkey"),
		hotkeyRepeatCancels: make(map[string]context.CancelFunc),
	}
}

// Register registers the hotkeys for bundleID.
func (b *Binder) Register(bundleID string) { b.registerHotkeys(bundleID) }

// RefreshFor re-registers hotkeys for bundleID, or the focused app when empty.
func (b *Binder) RefreshFor(bundleID string) { b.refreshHotkeysForAppOrCurrent(bundleID) }

// StopAllRepeats cancels every running held key repeat.
func (b *Binder) StopAllRepeats() { b.stopAllHotkeyRepeats() }

// Unregister drops every hotkey and stops their repeats. It takes the
// registration lock so nothing re-registers mid teardown.
func (b *Binder) Unregister() {
	b.hotkeyRegistrationMu.Lock()
	defer b.hotkeyRegistrationMu.Unlock()

	b.unregisterLocked()
}

// Close waits for any registration in progress, unregisters every hotkey, and
// refuses later registrations.
//
// Quit must call it while the event loop still runs. On macOS registration
// waits on the main queue, so doing this in cleanup after the loop stops can
// deadlock on the registration lock.
func (b *Binder) Close() {
	b.hotkeyRegistrationMu.Lock()
	defer b.hotkeyRegistrationMu.Unlock()

	b.unregisterLocked()
	b.closed = true
}

// ForceRefresh unregisters and registers again for the focused app. Use it
// after a config reload, where RefreshFor would skip an unchanged bundle ID.
func (b *Binder) ForceRefresh() {
	b.Unregister()
	b.RefreshFor("")
}

// Restore re-registers hotkeys if the daemon is enabled and they are down.
// Used after a config reload fails.
func (b *Binder) Restore() {
	b.hotkeyRegistrationMu.Lock()
	defer b.hotkeyRegistrationMu.Unlock()

	if b.closed || b.appState == nil || !b.appState.IsEnabled() || b.appState.HotkeysRegistered() {
		return
	}

	// Query focus again. It can change while the reload alert is up.
	bundleID := ""

	if b.actionService != nil {
		focused, err := b.actionService.FocusedAppBundleID(b.context())
		if err == nil {
			bundleID = focused
		}
	}

	// Excluded app in front. The focus change away from it registers them.
	if b.settings().IsAppExcluded(bundleID) {
		return
	}

	b.registerHotkeys(bundleID)
	b.appState.SetHotkeysRegistered(true)
	b.currentHotkeyBundleID = bundleID

	b.logger.Debug("Hotkeys restored after failed config reload")
}

// Reregister rebuilds the hotkey table for the focused app under one lock.
// Needed after a keyboard layout change, which remaps every keycode.
func (b *Binder) Reregister() {
	b.hotkeyRegistrationMu.Lock()
	defer b.hotkeyRegistrationMu.Unlock()

	if b.closed {
		return
	}

	if b.appState == nil || !b.appState.HotkeysRegistered() {
		b.logger.Debug("Hotkeys not currently registered; skipping re-registration")

		return
	}

	b.unregisterLocked()

	// Query focus so [[app_configs]] overrides match the current app.
	bundleID := ""

	if b.actionService != nil {
		focused, err := b.actionService.FocusedAppBundleID(b.context())
		if err == nil {
			bundleID = focused
		}
	}

	b.currentHotkeyBundleID = bundleID
	b.registerHotkeys(bundleID)
	b.appState.SetHotkeysRegistered(true)
}

// RunActions dispatches a binding's steps under source without waiting. Non
// hotkey callers such as the Mission Control hooks use it too.
func (b *Binder) RunActions(source string, actions []string) {
	b.dispatchHotkeyActionsAsync(source, actions)
}

// unregisterLocked drops the hotkey table. The caller holds
// hotkeyRegistrationMu.
func (b *Binder) unregisterLocked() {
	if b.appState == nil || !b.appState.HotkeysRegistered() {
		return
	}

	b.logger.Debug("Unregistering current hotkeys")
	b.stopAllHotkeyRepeats()

	if b.hotkeyManager != nil {
		b.hotkeyManager.UnregisterAll()
	}

	b.appState.SetHotkeysRegistered(false)
}

// context returns the daemon context, or a background one before it exists.
func (b *Binder) context() context.Context {
	if b.ctx == nil {
		return context.Background()
	}

	if ctx := b.ctx(); ctx != nil {
		return ctx
	}

	return context.Background()
}

// settings returns the live config, or an empty one if none is wired.
func (b *Binder) settings() *config.Config {
	if b.configSnapshot == nil {
		return &config.Config{}
	}

	if cfg := b.configSnapshot(); cfg != nil {
		return cfg
	}

	return &config.Config{}
}
