package app

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"runtime/metrics"
	"syscall"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/ipc"
	"github.com/y3owk1n/neru/internal/adapter/logger"
	"github.com/y3owk1n/neru/internal/adapter/platform"
	"github.com/y3owk1n/neru/internal/app/keybinding"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/event"
)

const (
	// SystrayQuitTimeout is the timeout for systray quit.
	SystrayQuitTimeout = 10 * time.Second
	// StopTimeout is the timeout for IPC server stop during cleanup.
	StopTimeout = 5 * time.Second

	// HighMemoryThreshold is the heap size that triggers GC (100MB).
	HighMemoryThreshold = 100 * 1024 * 1024

	// LowMemoryThreshold is the heap size that ends aggressive GC (50MB).
	LowMemoryThreshold = 50 * 1024 * 1024

	// HighMemoryGCInterval is the GC interval when memory pressure is high.
	HighMemoryGCInterval = 1 * time.Minute

	// LowMemoryGCInterval is the GC interval when memory pressure is normal.
	LowMemoryGCInterval = 5 * time.Minute

	// BytesPerMB is the number of bytes in a megabyte.
	BytesPerMB = 1024 * 1024

	// metricHeapObjects is live heap bytes, like MemStats.HeapAlloc.
	metricHeapObjects = "/memory/classes/heap/objects:bytes"

	// metricGCGoal is the GC heap goal, like MemStats.NextGC.
	metricGCGoal = "/gc/heap/goal:bytes"
)

// Run starts the main application loop and initializes all subsystems.
func (a *App) Run() error {
	cfg := a.configSnapshot()
	a.logger.Info("Starting Neru",
		zap.String("version", ipc.BuildVersion()),
		zap.String("platform", string(platform.CurrentOS())),
		zap.String("config_path", a.ConfigPath),
		zap.String("log_level", cfg.Logging.LogLevel),
		zap.Bool("file_logging", !cfg.Logging.DisableFileLogging))

	// Right after the identity line, before anything can fail.
	announceBuildBoundary(a.logger, platform.CurrentOS(), cgoEnabled)

	err := a.ipcServer.Start(a.ctx)
	if err != nil {
		// Also logged because main prints the error only to stderr, which
		// isn't in the log file.
		a.logger.Error("Failed to start IPC server", zap.Error(err))

		return derrors.Wrap(err, derrors.CodeIPCFailed, "failed to start IPC server")
	}

	a.logger.Debug("IPC server started")

	// Start the watcher last. Hooks, callbacks and hotkeys must be in place
	// or its first activation is dropped (#1348, ADR 0005). Pinned by
	// TestSimulation_FocusWatchOrder.
	// Nothing that can block goes ahead of it. The observers below make a
	// session bus round trip on Linux.
	a.startHooks()
	a.registerAppWatcherCallbacks()

	a.hotkeys.RefreshFor("")
	a.logger.Debug("Hotkeys initialized")

	a.appWatcher.Start()
	a.logger.Debug("App watcher started")

	// Follow light and dark mode without a restart.
	a.setupThemeObserver()

	// After hotkeys, since what it arms can run an action sequence. Re-read
	// the config under configApplyMu, since IPC can already reload.
	a.configApplyMu.Lock()
	current := a.configSnapshot()
	a.applyMissionControlDetection(current)
	a.prepareVimRead(current)
	a.configApplyMu.Unlock()

	a.setupSleepObserver()

	a.startLivenessWatcher()

	if cfg.Grid.EnableGC {
		ctx, cancel := context.WithCancel(a.ctx)
		a.gcCancel = cancel

		go func() {
			a.logger.Debug("Starting adaptive GC based on memory pressure")

			currentInterval := LowMemoryGCInterval

			ticker := time.NewTicker(currentInterval)
			defer ticker.Stop()

			for {
				select {
				case <-ticker.C:
					highMemory := a.adaptiveGC()

					newInterval := LowMemoryGCInterval
					if highMemory {
						newInterval = HighMemoryGCInterval
					}

					if newInterval != currentInterval {
						ticker.Reset(newInterval)
						currentInterval = newInterval
						a.logger.Debug("Adjusted GC interval",
							zap.Duration("new_interval", newInterval),
							zap.Bool("high_memory", highMemory))
					}
				case <-ctx.Done():
					return
				}
			}
		}()
	}

	a.printStartupInfo()

	a.events.Publish(event.Event{Name: event.Ready})

	return a.waitForShutdown()
}

// readMemMetrics reads heap size and GC goal via runtime/metrics, which skips
// the stop-the-world pause of runtime.ReadMemStats. Returns zeros if the
// metrics are missing.
func readMemMetrics() (uint64, uint64) {
	samples := []metrics.Sample{
		{Name: metricHeapObjects},
		{Name: metricGCGoal},
	}
	metrics.Read(samples)

	var heapAlloc, nextGC uint64

	if samples[0].Value.Kind() == metrics.KindUint64 {
		heapAlloc = samples[0].Value.Uint64()
	}

	if samples[1].Value.Kind() == metrics.KindUint64 {
		nextGC = samples[1].Value.Uint64()
	}

	return heapAlloc, nextGC
}

// adaptiveGC runs GC under memory pressure and reports whether pressure is
// high.
func (a *App) adaptiveGC() bool {
	heapAlloc, nextGC := readMemMetrics()

	heapAllocMB := heapAlloc / BytesPerMB
	highThresholdMB := uint64(HighMemoryThreshold / BytesPerMB)
	lowThresholdMB := uint64(LowMemoryThreshold / BytesPerMB)

	// Hysteresis, so GC doesn't flap.
	if heapAllocMB >= highThresholdMB {
		a.gcAggressiveMode = true
	}

	if !a.gcAggressiveMode {
		a.logger.Debug("Skipping GC, memory usage normal",
			zap.Uint64("heap_alloc_mb", heapAllocMB),
			zap.Bool("aggressive_mode", false))

		return false
	}

	a.logger.Debug("Running GC due to high memory pressure",
		zap.Uint64("heap_alloc_mb", heapAllocMB),
		zap.Uint64("next_gc_mb", nextGC/BytesPerMB),
		zap.Bool("aggressive_mode", true))
	runtime.GC()

	// Re-read for the post-GC heap size.
	postGCHeapAlloc, _ := readMemMetrics()
	postGCHeapAllocMB := postGCHeapAlloc / BytesPerMB

	// Leave aggressive mode below the low threshold.
	if postGCHeapAllocMB < lowThresholdMB {
		a.gcAggressiveMode = false
		a.logger.Debug("Exiting aggressive GC mode",
			zap.Uint64("heap_alloc_mb", postGCHeapAllocMB))
	}

	return true
}

// registerAppWatcherCallbacks registers the app watcher handlers. Runs before
// the watcher starts, so nothing here may block (see Run).
func (a *App) registerAppWatcherCallbacks() {
	a.appWatcher.OnActivate(func(_, bundleID string) {
		a.handleAppActivation(bundleID)
	})

	// These change the screen without an accessibility notification (app
	// switch, a UI agent like Notification Center taking focus, a menu opening
	// or closing), so open hints rescan. NoteUIChange takes no handler lock,
	// so it's safe on the main queue.
	a.appWatcher.OnUIChanged(a.modes.NoteUIChange)
	a.appWatcher.OnFrontAppSwitch(func(_, _ string) { a.modes.NoteUIChange() })
	a.appWatcher.OnMenuTrackingChanged(a.modes.NoteUIChange)

	// Monitor plug, unplug and resolution changes.
	a.appWatcher.OnScreenParametersChanged(func() {
		a.HandleScreenParametersChange()
	})

	a.appWatcher.OnMissionControlActivated(func() {
		a.events.Publish(event.Event{Name: event.MissionControlActivated})
		a.modes.NoteUIChange()

		cfg := a.configSnapshot()
		if len(cfg.Hints.OnMissionControlActivated) > 0 && cfg.Hints.DetectMissionControl {
			a.logger.Debug("Running Mission Control activated actions",
				zap.Int("action_count", len(cfg.Hints.OnMissionControlActivated)))
			a.hotkeys.RunActions(
				"mission_control_activated",
				cfg.Hints.OnMissionControlActivated,
			)
		}
	})

	a.appWatcher.OnMissionControlDeactivated(func() {
		a.events.Publish(event.Event{Name: event.MissionControlDeactivated})
		a.modes.NoteUIChange()

		cfg := a.configSnapshot()
		if len(cfg.Hints.OnMissionControlDeactivated) > 0 && cfg.Hints.DetectMissionControl {
			a.logger.Debug("Running Mission Control deactivated actions",
				zap.Int("action_count", len(cfg.Hints.OnMissionControlDeactivated)))
			a.hotkeys.RunActions(
				"mission_control_deactivated",
				cfg.Hints.OnMissionControlDeactivated,
			)
		}
	})
}

// HandleScreenParametersChange handles a display change (monitor plugged or
// unplugged, resolution change, waking to a new arrangement) by refitting the
// open mode to the new layout. Events arriving mid-handling coalesce into one
// retry.
func (a *App) HandleScreenParametersChange() {
	if !a.appState.TrySetScreenChangeProcessing() {
		return
	}

	defer func() {
		if r := recover(); r != nil {
			a.logger.Error("Panic during screen change processing", zap.Any("recovered", r))
			// Clear both flags so later screen changes aren't blocked.
			a.appState.ResetScreenChangeProcessing()
		}
	}()

	for {
		a.processScreenChange()
		// After the mode is back on screen, so a hook sees the new layout.
		a.events.Publish(event.Event{Name: event.ScreenChange})

		// Loop if another change arrived meanwhile. The processing flag stays
		// set when a retry is pending, so no other goroutine gets in.
		if !a.appState.FinishScreenChangeProcessing() {
			return
		}
	}
}

// processScreenChange lets the mode handler refit the active mode, then
// resizes the overlay for modes that rebuilt nothing (scroll, monitor picker,
// a disabled mode). The resize is skipped when the handler says the overlay
// needs nothing, since resizing shows it.
func (a *App) processScreenChange() {
	ctx := a.ctx

	overlayNeedsResize := a.modes.RefreshActiveModeForScreenChange(ctx)
	if !overlayNeedsResize || a.overlayPort == nil {
		return
	}

	refreshErr := a.overlayPort.Refresh(ctx)
	if refreshErr != nil && !derrors.IsNotSupported(refreshErr) {
		a.logger.Warn("Failed to resize the overlay after a screen change",
			zap.Error(refreshErr))
	}
}

// handleAppActivation responds to application activation events.
func (a *App) handleAppActivation(bundleID string) {
	cfg := a.configSnapshot()

	// PublishFocusedApp must stay lock free, since this runs inline on the
	// macOS main queue (ADR 0005).
	a.modes.PublishFocusedApp(bundleID)

	// After publishing, so an on_app_focus hook that opens a mode gets the
	// right keymap.
	a.events.Publish(event.Event{Name: event.AppFocus, BundleID: bundleID})

	// The tap's passthrough list must update before the next key, so push it.
	// Goroutine, since it takes h.mu and this is the macOS main queue (ADR
	// 0005). Racing activations converge on the last one published.
	go a.modes.RefreshPassthroughForFocusedAppChange()

	if a.appState.CurrentMode() == domain.ModeIdle {
		go a.hotkeys.RefreshFor(bundleID)
	} else {
		// Defer the refresh until the mode exits.
		a.appState.SetHotkeyRefreshPending(true)
	}

	if cfg.Hints.Enabled {
		a.handleAdditionalAccessibility(bundleID)
	}
}

// handleAdditionalAccessibility primes the app's accessibility tree, which
// Electron, Chromium and Firefox build asynchronously. Each activation cancels
// the previous priming. PrimeApplication bounds its own wait.
func (a *App) handleAdditionalAccessibility(bundleID string) {
	ctx, cancel := context.WithCancel(a.ctx)

	a.primingMu.Lock()
	if a.primingCancel != nil {
		a.primingCancel()
	}

	a.primingCancel = cancel
	a.primingMu.Unlock()

	go func() {
		defer cancel()

		_, err := a.accessibility.PrimeApplication(ctx, bundleID)
		if err != nil {
			a.logger.Debug("Accessibility priming failed", zap.Error(err))
		}
	}()
}

// printStartupInfo logs startup info, including the hotkey binding count.
func (a *App) printStartupInfo() {
	a.logger.Info("Neru is running")

	cfg := a.configSnapshot()

	registeredBindings := 0
	for _, actions := range cfg.Hotkeys.Bindings {
		if len(actions) == 0 {
			continue
		}

		if keybinding.ActionsReferenceDisabledMode(actions, cfg) {
			continue
		}

		registeredBindings++
	}

	a.logger.Debug("Configured hotkey bindings", zap.Int("count", registeredBindings))
}

// waitForShutdown waits for a shutdown signal and shuts down gracefully.
func (a *App) waitForShutdown() error {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	programmatic := false

	select {
	case <-sigChan:
		// OS signal.
	case <-a.stopChan:
		// Programmatic stop, like systray quit on macOS. The run loop has
		// already exited, so platformQuit would hang.
		programmatic = true
	}

	a.logger.Info("Received shutdown signal, starting graceful shutdown")

	if programmatic {
		signal.Stop(sigChan)
		a.logger.Info("Graceful shutdown completed")

		return nil
	}

	a.logger.Info("Shutting down gracefully, press Ctrl+C again to force quit")

	done := make(chan struct{})

	go func() {
		a.stopPlatformLoop()
		close(done)
	}()

	// A timer, so it can be stopped.
	timer := time.NewTimer(SystrayQuitTimeout)

	select {
	case <-done:
		timer.Stop()
		a.logger.Info("Graceful shutdown completed")

		signal.Stop(sigChan)

		return nil
	case <-sigChan:
		a.logger.Warn("Received second signal, forcing shutdown")
		os.Exit(1)
	case <-timer.C:
		a.logger.Error("Shutdown timeout exceeded, forcing shutdown")
		os.Exit(1)
	}

	return nil
}

// Stop gracefully stops the application.
func (a *App) Stop() {
	a.stopOnce.Do(func() {
		if a.stopChan != nil {
			close(a.stopChan)
		}
	})
}

// Quit triggers a graceful shutdown of the application.
func (a *App) Quit() {
	a.Stop()
	a.stopPlatformLoop()
}

// stopPlatformLoop dismisses any alert, closes the hotkey binder (see
// Binder.Close), then calls platformQuit. On macOS a failed reload's alert
// blocks the main thread, and closing the binder waits on it.
func (a *App) stopPlatformLoop() {
	platformDismissAlert()

	if a.hotkeys != nil {
		a.hotkeys.Close()
	}

	platformQuit()
}

// Cleanup tears everything down. Safe to call more than once.
func (a *App) Cleanup() {
	a.cleanupOnce.Do(func() {
		// Before the cancel below ends its steps' context.
		a.runQuitHook()

		// Signal shutdown to everything.
		if a.cancel != nil {
			a.cancel()
		}
		// Stop background GC.
		if a.gcCancel != nil {
			a.gcCancel()
		}

		// Stop hooks first so the mode exit below starts none against
		// components about to be released.
		a.stopHooks()

		a.ExitMode()

		if a.modes != nil {
			a.modes.ShowSystemCursor()
		}
		// The theme observer clears its handler first, so an in-flight KVO
		// callback is a no-op.
		a.stopThemeObserver()
		a.stopSleepObserver()
		// The watcher drives the taps and hotkeys torn down below.
		a.waitForLivenessWatcher()
		// Stop IPC to refuse new requests. Fresh context, since a.ctx is
		// canceled and Stop would fail at once.
		if a.ipcServer != nil {
			stopCtx, stopCancel := context.WithTimeout(context.Background(), StopTimeout)

			stopServerErr := a.ipcServer.Stop(stopCtx)

			stopCancel()

			if stopServerErr != nil {
				a.logger.Error("Failed to stop IPC server", zap.Error(stopServerErr))
			}
		}

		// So a stale callback can't re-register hotkeys.
		a.unregisterLayoutChangeHandler()

		if a.hotkeyManager != nil {
			a.hotkeys.Unregister()
		}

		// Unsubscribe before the overlay goes. This only narrows the window,
		// since AppState notifies on goroutines. The darwin manager closes it by
		// serializing SetSharingType with teardown.
		if a.screenShareSubscriptionID != 0 {
			a.appState.OffScreenShareStateChanged(a.screenShareSubscriptionID)
			a.screenShareSubscriptionID = 0
		}

		// Tap before overlay (#1515). Destroying the tap drains queued keys
		// into the mode handler, which draws, so the overlay must still be
		// there.
		if a.eventTap != nil {
			a.eventTap.Destroy()
		}

		if a.overlayPort != nil {
			a.overlayPort.Destroy()
		}

		// Releases the AT-SPI D-Bus connection and a11y status on Linux.
		if a.axClient != nil {
			closeErr := a.axClient.Close()
			if closeErr != nil {
				a.logger.Error("Failed to close accessibility client", zap.Error(closeErr))
			}
		}
		// Sync and close the logger.
		loggerSyncErr := logger.Sync()
		if loggerSyncErr != nil {
			a.logger.Error("Failed to sync logger", zap.Error(loggerSyncErr))
		}

		a.appWatcher.Stop()

		loggerCloseErr := logger.Close()
		if loggerCloseErr != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to close logger: %v\n", loggerCloseErr)
		}
	})
}
