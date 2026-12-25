package keybinding

import (
	"context"
	"strings"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/heldrepeat"
	"github.com/y3owk1n/neru/v2/internal/app/sequence"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// ActionsReferenceDisabledMode reports whether any action in the list activates
// a mode disabled in the config. It checks every action, so
// ["exec echo test", "hints"] is skipped when hints is off.
func ActionsReferenceDisabledMode(actions []string, cfg *config.Config) bool {
	hintsStr := domain.ModeString(domain.ModeHints)
	gridStr := domain.ModeString(domain.ModeGrid)

	recursiveGridStr := domain.ModeString(domain.ModeRecursiveGrid)
	bisectStr := domain.ModeString(domain.ModeBisect)

	return anyBindingStep(actions, cfg, func(step string) bool {
		switch mode := commandOf(step); {
		case mode == hintsStr && !cfg.Hints.Enabled:
			return true
		case mode == gridStr && !cfg.Grid.Enabled:
			return true
		case mode == recursiveGridStr && !cfg.RecursiveGrid.Enabled:
			return true
		case mode == bisectStr && !cfg.Bisect.Enabled:
			return true
		default:
			return false
		}
	})
}

// registerHotkeys registers global hotkeys for bundleID. When bundleID is set
// and per-app overrides exist, those replace the [hotkeys] bindings.
func (b *Binder) registerHotkeys(bundleID string) {
	cfg := b.settings()

	bindings := cfg.Hotkeys.Bindings
	if bundleID != "" && cfg.HasGlobalAppHotkeyOverrides() {
		bindings = cfg.GlobalHotkeysForApp(bundleID)
	}

	// Chords the backend accepted. A chord another process registered is
	// refused and skipped. The taps need this list (see
	// Deps.PublishRegisteredHotkeys).
	registered := make([]string, 0, len(bindings))
	requested := 0

	defer func() {
		if b.publishRegistered != nil {
			b.publishRegistered(registered)
		}

		b.appState.SetHotkeyCounts(len(registered), requested)
	}()

	for key, actions := range bindings {
		trimmedKey := strings.TrimSpace(key)

		if trimmedKey == "" || len(actions) == 0 {
			continue
		}

		if ActionsReferenceDisabledMode(actions, cfg) {
			continue
		}

		requested++

		bindKey := keyvocab.CanonicalHotkeyForPlatform(trimmedKey)
		bindActions := actions

		var registerHotkeyErr error

		// With release events, decide at each press whether to repeat. The
		// answer depends on the per-mode override, known only at press time.
		if releaseManager, ok := b.hotkeyManager.(ports.HotkeyReleaseRegistrar); ok {
			_, registerHotkeyErr = releaseManager.RegisterWithRelease(
				bindKey,
				func() {
					b.dispatchModeAwareHeldHotkey(bindKey, bindActions)
				},
				func() {
					b.stopHotkeyRepeat(bindKey)
				},
			)
		} else {
			// No release events, so no held repeat. Every shipped manager has
			// them. The port's optional extension rules require this fallback.
			_, registerHotkeyErr = b.hotkeyManager.Register(bindKey, func() {
				b.dispatchModeAwareHotkeyAsync(bindKey, bindActions)
			})
		}

		if registerHotkeyErr != nil {
			b.logger.Warn(
				"Failed to register hotkey binding",
				zap.String("key", trimmedKey),
				zap.Int("action_count", len(actions)),
				zap.Error(registerHotkeyErr),
			)

			continue
		}

		registered = append(registered, bindKey)
	}

	b.logger.Debug("Hotkeys registered",
		zap.Int("count", len(registered)),
		zap.String("bundle_id", bundleID))
}

// dispatchModeAwareHotkeyAsync dispatches a global hotkey once, preferring the
// active mode's binding for the key. The global tap eats the event before the
// mode tap sees it, so the override is resolved here. Used by backends without
// release events.
func (b *Binder) dispatchModeAwareHotkeyAsync(key string, globalActions []string) {
	actions := globalActions

	if b.modes != nil {
		if overrideActions, ok := b.modes.ModeHotkeyOverride(key); ok {
			actions = overrideActions
		}

		// Suppress modifiers now so the mode tap sees them suppressed before
		// the debounce timer fires.
		if actionsContainModeSwitch(actions, b.settings()) {
			b.modes.SuppressModifiersForHotkey(ModifiersFromKey(key))
		}
	}

	b.dispatchHotkeyActionsAsync(key, actions)
}

// dispatchModeAwareHeldHotkey handles a hotkey press on backends with release
// events. It runs the effective binding, repeating while held if repeat is on
// and the binding is one repeatable action. stopHotkeyRepeat cancels the
// repeat on release.
func (b *Binder) dispatchModeAwareHeldHotkey(key string, globalActions []string) {
	var (
		override    []string
		hasOverride bool
	)

	if b.modes != nil {
		override, hasOverride = b.modes.ModeHotkeyOverride(key)
	}

	actions, repeat := b.effectiveHeldHotkey(
		hasOverride,
		override,
		globalActions,
		b.settings(),
	)

	// Suppress modifiers before the async dispatch or startHotkeyRepeat, so the
	// mode tap sees them suppressed before the debounce timer fires.
	if b.modes != nil && actionsContainModeSwitch(actions, b.settings()) {
		b.modes.SuppressModifiersForHotkey(ModifiersFromKey(key))
	}

	if repeat && b.startMotion(key, actions) {
		return
	}

	if repeat {
		b.startHotkeyRepeat(key, actions)

		return
	}

	b.dispatchHotkeyActionsAsync(key, actions)
}

// startMotion presses key into the glide's held set when its binding
// qualifies, reporting whether it did. The release callback drops it again.
func (b *Binder) startMotion(key string, actions []string) bool {
	if b.motion == nil {
		return false
	}

	dir, step, ok := b.settings().HeldRepeat.HeldMotion(actions)
	if !ok {
		return false
	}

	b.motion.Press(key, dir, step)

	return true
}

// effectiveHeldHotkey returns the actions a hotkey press runs and whether they
// repeat while held. A per-mode override wins, and repeat is judged from the
// resolved actions.
func (b *Binder) effectiveHeldHotkey(
	hasOverride bool,
	override, globalActions []string,
	cfg *config.Config,
) ([]string, bool) {
	actions := globalActions
	if hasOverride {
		actions = override
	}

	return actions, b.hotkeyActionsRepeatWhileHeld(actions, cfg)
}

func (b *Binder) dispatchHotkeyActionsAsync(key string, actions []string) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				b.logger.Error(
					"Panic in hotkey handler",
					zap.Any("recover", r),
					zap.String("key", key),
				)
			}
		}()

		b.runActionSequence(key, actions)
	}()
}

func (b *Binder) startHotkeyRepeat(key string, actions []string) {
	cfg := b.settings().HeldRepeat
	if !cfg.Enabled {
		return
	}

	ctx, cancel := context.WithCancel(b.context())

	b.hotkeyRepeatMu.Lock()

	if b.hotkeyRepeatCancels == nil {
		b.hotkeyRepeatCancels = make(map[string]context.CancelFunc)
	}

	oldCancel := b.hotkeyRepeatCancels[key]
	if oldCancel != nil {
		delete(b.hotkeyRepeatCancels, key)
	}

	b.hotkeyRepeatCancels[key] = cancel
	b.hotkeyRepeatMu.Unlock()

	if oldCancel != nil {
		oldCancel()
	}

	go func() {
		defer func() {
			if r := recover(); r != nil {
				b.logger.Error(
					"Panic in repeating hotkey handler",
					zap.Any("recover", r),
					zap.String("key", key),
				)
			}
		}()

		b.runActionSequence(key, actions)

		heldrepeat.Run(ctx, cfg, actions, func(tickActions []string) {
			b.runActionSequence(key, tickActions)
		})
	}()
}

func (b *Binder) stopHotkeyRepeat(key string) {
	b.motion.Release(key)

	b.hotkeyRepeatMu.Lock()

	cancel := b.hotkeyRepeatCancels[key]
	if cancel != nil {
		delete(b.hotkeyRepeatCancels, key)
	}
	b.hotkeyRepeatMu.Unlock()

	if cancel != nil {
		cancel()
	}
}

func (b *Binder) stopAllHotkeyRepeats() {
	b.motion.ReleaseAll()

	b.hotkeyRepeatMu.Lock()
	cancels := b.hotkeyRepeatCancels
	b.hotkeyRepeatCancels = nil
	b.hotkeyRepeatMu.Unlock()

	for _, cancel := range cancels {
		cancel()
	}
}

func (b *Binder) hotkeyActionsRepeatWhileHeld(actions []string, cfg *config.Config) bool {
	if !cfg.HeldRepeat.Enabled {
		return false
	}

	return action.IsHeldRepeatAction(action.Name(config.HeldRepeatActionName(actions)))
}

// ModifiersFromKey returns the modifiers in a hotkey spec, so a mode it opens
// can suppress the ones still held.
func ModifiersFromKey(key string) action.Modifiers {
	var mods action.Modifiers

	for part := range strings.SplitSeq(keyvocab.NormalizeKeyForComparison(key), "+") {
		switch strings.TrimSpace(part) {
		case "cmd":
			mods |= action.ModCmd
		case "shift":
			mods |= action.ModShift
		case "alt":
			mods |= action.ModAlt
		case "ctrl":
			mods |= action.ModCtrl
		}
	}

	return mods
}

// actionsContainModeSwitch reports whether any action enters a mode, built in
// or declared ("mode <name>"). Idle doesn't count.
func actionsContainModeSwitch(actions []string, cfg *config.Config) bool {
	return anyBindingStep(actions, cfg, func(step string) bool {
		mode, isMode := modecmd.LookupMode(commandOf(step))

		return isMode && mode != domain.ModeIdle
	})
}

// commandOf returns the first word of an action string, or "" if blank.
func commandOf(actionStr string) string {
	fields := strings.Fields(strings.TrimSpace(actionStr))
	if len(fields) == 0 {
		return ""
	}

	return fields[0]
}

// maxInspectedSteps caps how many steps a binding inspection looks at.
// Nested macros can fan out, and this runs on the key press path. Past the
// cap the answer is false.
const maxInspectedSteps = 256

// anyBindingStep reports whether pred holds for any step the binding will run,
// following "run" and "macro" as deep as the executor does. Stops at the first
// match.
func anyBindingStep(actions []string, cfg *config.Config, pred func(step string) bool) bool {
	budget := maxInspectedSteps

	return anyBindingStepAtDepth(actions, cfg, 0, &budget, pred)
}

// anyBindingStepAtDepth walks one sequence, recursing into nested ones up to
// sequence.MaxDepth, where the executor refuses to run them.
func anyBindingStepAtDepth(
	actions []string,
	cfg *config.Config,
	depth int,
	budget *int,
	pred func(step string) bool,
) bool {
	for _, actionStr := range actions {
		trimmed := strings.TrimSpace(actionStr)
		if trimmed == "" {
			continue
		}

		if *budget <= 0 {
			return false
		}

		*budget--

		nested := nestedSteps(trimmed, cfg, depth)
		if nested == nil {
			if pred(trimmed) {
				return true
			}

			continue
		}

		if anyBindingStepAtDepth(nested, cfg, depth+1, budget, pred) {
			return true
		}
	}

	return false
}

// nestedSteps returns the steps inside a "run" or "macro" step, or nil for an
// ordinary action, an unknown macro, or nesting past the executor's limit.
func nestedSteps(step string, cfg *config.Config, depth int) []string {
	if depth >= sequence.MaxDepth {
		return nil
	}

	// splitArgs quotes the same way the executor does.
	switch commandOf(step) {
	case domain.CommandRun:
		return splitArgs(step)[1:]
	case config.MacroCommand:
		if cfg == nil {
			return nil
		}

		name, args, _ := config.ParseMacroCall(step)

		body, defined := cfg.Macros[name]
		if !defined {
			return nil
		}

		return config.ExpandMacroSteps(body, args)
	default:
		return nil
	}
}

// splitArgs tokenises an action step. The rules live in config, which also
// uses them to validate macro calls.
func splitArgs(input string) []string {
	return config.SplitStepArgs(input)
}

// refreshHotkeysForAppOrCurrent registers or drops hotkeys based on whether
// Neru is enabled and the focused app is excluded.
func (b *Binder) refreshHotkeysForAppOrCurrent(bundleID string) {
	b.hotkeyRegistrationMu.Lock()
	defer b.hotkeyRegistrationMu.Unlock()

	if b.closed {
		return
	}

	if !b.appState.IsEnabled() {
		if b.appState.HotkeysRegistered() {
			b.logger.Debug("Neru disabled; unregistering hotkeys")
			b.stopAllHotkeyRepeats()
			b.hotkeyManager.UnregisterAll()
			b.appState.SetHotkeysRegistered(false)
		}

		return
	}

	cfg := b.settings()

	if bundleID == "" {
		ctx := b.context()

		var bundleIDErr error

		bundleID, bundleIDErr = b.actionService.FocusedAppBundleID(ctx)
		if bundleIDErr != nil {
			// Fail open. Wayland has no focus query, so register global
			// hotkeys with no bundle ID. Warn only when excluded_apps is set
			// and can't be enforced.
			logFn := b.logger.Debug
			if len(cfg.General.ExcludedApps) > 0 {
				logFn = b.logger.Warn
			}

			logFn(
				"Focused app unknown; registering global hotkeys without per-app exclusion (configured excluded_apps are not enforced)",
				zap.Int("excluded_apps", len(cfg.General.ExcludedApps)),
				zap.Error(bundleIDErr),
			)

			bundleID = ""
		}
	}

	if cfg.IsAppExcluded(bundleID) {
		if b.appState.HotkeysRegistered() {
			b.logger.Debug("Focused app excluded; unregistering global hotkeys",
				zap.String("bundle_id", bundleID))
			b.stopAllHotkeyRepeats()
			b.hotkeyManager.UnregisterAll()
			b.appState.SetHotkeysRegistered(false)
		}

		return
	}

	if !b.appState.HotkeysRegistered() {
		b.registerHotkeys(bundleID)
		b.appState.SetHotkeysRegistered(true)
	} else if bundleID != b.currentHotkeyBundleID && cfg.HasGlobalAppHotkeyOverrides() {
		// Focus moved to another app. Re-register with its bindings.
		b.stopAllHotkeyRepeats()
		b.hotkeyManager.UnregisterAll()
		b.registerHotkeys(bundleID)
	}

	b.currentHotkeyBundleID = bundleID
}
