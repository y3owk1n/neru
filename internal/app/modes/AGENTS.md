# Mode handler — locking contract (deadlock hazard)

`modes.Handler` is split so the compiler enforces the locking. The outer `Handler` owns the mutexes (`mu`, called `h.mu` below, plus `moveMonitorMu`, `snapMu` and `seqMu`) and the exported entry points (`HandleKeyPress`, `ActivateMode`, `ExitMode`, …).

Each entry point locks `h.mu` and delegates to the embedded `handlerState`. That type holds every field and lock-held method and has no mutex. Modes are built on `*handlerState`, so calling a locking entry point from locked context is a compile error.

A few exported methods do not lock `h.mu` on entry. `NoteUIChange` and `PublishFocusedApp` never take it. `MoveMonitor` / `MoveMonitorByName` and `Snap` take it only in short holds under their own mutex.

- **Deferred callbacks (timers, goroutines) re-enter through `handlerState.outer`. Never call a locking entry point through it from a method running under `h.mu`.** That self-deadlocks. Taking one of `outer`'s mutexes directly is allowed. `beginSequence` takes `outer.seqMu`, and hints hands `&outer.mu` to the hint manager so it can assert the lock is held.

## Lock order

"A above B" means A may be held while B is taken, never the reverse. **Any new mutex needs a stated position in that order**, here and in `modeLockOrder` (`internal/architecture/mode_lock_registry_test.go`). That test fails when a mutex declared in this package has no position.

**Above `h.mu`:**

- `App.configApplyMu` serializes a config reload and `config set`. It is held across `reconfigureAfterUpdate`, which reaches `modes.UpdateConfig` (and so `h.mu`), the overlay's `ApplyConfig` (`StyleResolver.applyMu`), `App.configMu`, `AppState.mu` and `Bus.mu`.
- `App.enabledMu` is held by `App.SetEnabled` / `ToggleEnabled` across `ExitMode` and the hotkey refresh, so a stop racing a start applies in order. Nothing under `h.mu` may call either. On macOS the hotkey refresh can `dispatch_sync` to the main queue, so nothing on the main queue may take `enabledMu`. For this reason the tray toggle runs on the tray's goroutine.
- `moveMonitorMu` is held by `MoveMonitor` across two `h.mu` holds (the frame clear and the refresh). The animated cursor warp runs between them, outside `h.mu`. Never let a change to the lock cover the warp.
- `snapMu` is held by `Snap` across its scan and cursor move, which run with `h.mu` released. It takes `h.mu` only in short holds.

**Below `h.mu`, as leaves** (nothing holding one reaches `h.mu`):

- `StyleResolver.mu`, read, through the overlay adapter's draws. The handler holds no style source and reaches styles only by drawing. The resolver's `applyMu` is held across pushes into the render components. Handler context must never reach it (see the overlay calls below).
- The Linux overlay manager's `renderMu`, through every draw. `internal/adapter/overlay/AGENTS.md` covers the overlay's side of this edge.
- `hint.Manager.mu`, from `SetHints` / `Reset` / `HandleInput`. The manager runs its update callback after releasing its own mutex, still under `h.mu`.
- `HintService.mu` (`app/services/hint_service.go`). Nothing held under it does I/O or reaches the handler.
- `AppState.mu` (write), from `setAppMode` and `SetModeExitReason`.
- `heldmotion.Controller.mu`. The handler presses and releases glide keys under `h.mu`, and the controller's loop reaches only the system port. The ramp snapshot taken on the way in makes `App.configMu` (read) a leaf too. The config writer releases `configMu` before it reaches `modes.UpdateConfig`, and must keep doing so.
- The cursor animator's `mu` and `injectSem` (`adapter/platform/cursoranim`), through `SettleCursor` before a button action, a scroll and a mode exit's button release. A settle waits for at most one glide step's post, never for the glide to finish.
- `seqMu`. Dispatch claims a binding's single-flight slot under `h.mu`. The sequence's goroutine releases it while holding nothing else, so a sequence that re-enters the handler never waits on the slot.
- `hintAutoRefresh.mu` (`auto_refresh.go`). Hints activation and exit arm and disarm it under `h.mu`. The timer calls `fireHintRefresh`, which takes `h.mu` first. `NoteUIChange` takes only this mutex, so it may run on the main queue and the darwin observer thread.
- `event.Bus.mu`. It is held only across non-blocking sends, a watch catching up (`Subscription.Drain`) and a subscription's `close`, and it logs after release. That makes publishing safe under any lock and on the main queue, so a subscriber stays a channel reader. A callback or a blocking send under it would turn every publisher's edge into a deadlock.
  - Publishers under `h.mu` are `setAppMode`, `publishSelect` and `publishStickyModifiers`.
  - Switches, saves and restores publish under their owner's lock (`AppState.mu`, `CursorSlots.mu`, `enabledMu`, `moveMonitorMu`, `snapMu`, `configApplyMu`). So racing changes reach subscribers in the order they were applied.
- The event tap adapter's `mu` (`adapter/eventtap/adapter.go`), from `syncModifierPassthrough`. See the focus-change rule below.
- The UI-change watcher locks. Hints activation and exit start and stop the observer under `h.mu` (`WatchFocusedAppUI`, `StopWatchingUI`) and never wait on it.
  - Darwin posts both with `dispatch_async`.
  - Windows holds `uiWatch.mu` (`appwatcher/ui_watch_windows.go`) across a post to the pump thread. The first watch waits for that thread to publish its id.
  - Linux holds `appwatcher`'s `uiWatch.mu`, the AT-SPI client's `watchMu` and the watcher's `uiWatcher.mu`, each across a copy or a non-blocking hand-off, never two at once.
  - Every accessibility call into the watched app runs on a goroutine or thread that holds no lock. The exit disarms `hintAutoRefresh` before it stops the observer, so a late notification does nothing.
- The capture and vision locks, listed under "Captures under the lock" below.

**Off the lock entirely:**

- The hook runner's `hookRunner.mu` (`internal/app/hooks.go`) is taken alone. A hook goroutine runs sequences that take `h.mu`. So nothing holding `App.enabledMu`, `h.mu` or `Bus.mu` may wait on the runner or a hook.
- The screen-share subscriber's `applyMu` (`startup_phases.go`) sits above `AppState.mu` (read) and the overlay's sharing lock (`shareMu` on darwin, `captureMu` then `affinityMu` on Windows).

## What runs under `h.mu`

- **Every mode surface draws under `h.mu`.** Activation, keystrokes, theme and screen-change refreshes, the monitor-move clear and teardown all reach the overlay from locked context. That covers frames through `showFrame`, `redrawFrame` and `clearOverlayFrame` (`frames.go`), the grid update calls, the hint search input, and the virtual pointer hide in `ShowSystemCursor`. It applies to every mode. On activation and screen change it includes the whole `ShowFrame` window sequence.
- Teardown hides the indicators (`stopIndicatorPolling`) and clears the frame (`performCommonCleanup`). The indicator hide must stay under the lock, after the polling goroutine is joined. Otherwise a late tick puts the indicator back.
- **The indicator poller is the one path that draws after release.** `planIndicatorTick` takes `h.mu` with TryLock and returns a plan. Its caller `pollIndicatorsOnce` draws and calls `Flush` holding nothing (`indicator_polling.go`).
- **Nothing on the macOS main queue may take `h.mu`.** Today nothing does. The event tap only enqueues onto its dispatcher, the hotkey callback starts a goroutine, and the app watcher writes an atomic cell (`PublishFocusedApp`) and starts goroutines. The other half is the overlay's rule that no draw a mode reaches waits on the main queue (`TestManager_MonitorSelectNoMainWait`). Break either rule and a draw under `h.mu` can deadlock.
- **The four overlay calls that invert the lock order do not compile here.** `ApplyConfig`, `RefreshStyles`, `SetHiddenInScreenShare` and `Destroy` belong to the config, theme and shutdown paths, which run unlocked. From `h.mu`, `RefreshStyles` would take `StyleResolver.applyMu` and `Destroy` would `dispatch_sync` to the main queue.
- The handler holds the overlay as `overlaySurface` (`overlay.go`). It is the subset of `ports.OverlayPort` this package calls, declared at the consumer, and those four are not in it. That type is the only enforcement (ADR 0011). Never widen it with one of them. Never type-assert the field back to the full port either, because that would succeed. The package uses that idiom on other fields (`validation.go`, `cursor_visibility.go`, `vim.go`), never on this one.
- **The handler holds one overlay reference, `overlayPort`.** Each indicator service holds its own `ports.OverlayPort`. The Linux keyboard grab belongs to the event tap (#1938). No file here imports `internal/adapter`, and `internal/architecture/layering_test.go` fails if one does.

## Blocking under `h.mu`

`h.mu` serializes key handling. A call that stalls under it freezes the keyboard, mode exit included.

The line is **one-shot versus keystroke**. A one-shot the user is waiting on (an activation, a refresh, a capture) may block under the lock if it carries a bound the callee actually reads. A keystroke may not block at all. Channel sends, IPC and modal dialogs stay off the lock. So does any adapter call that can synchronously call back into the handler.

- **Every accessibility call that queries the platform tree under `h.mu` carries a deadline.** The element walk gets `HintTimeout` on activation (`hints.go`), monitor move (`monitor.go`) and screen change (`handler_refresh.go`). `validation.go` bounds its exclusion check with `ValidationTimeout`. A new call site that walks a tree needs its bound in the same change. The mouse port's calls post a synthesized event and return, so they need none.
- **A Go deadline is only worth adding where the callee reads it.** The darwin walk polls its context. `FocusedApplication` takes `_ context.Context` and makes a synchronous native call, so no context bounds it. For this reason no keystroke calls it (ADR 0005).
- The app watcher publishes the focused app into a lock-free cell, and the keymap settles from it (`keymap.go`). `resolveFocusedApp` asks only while nothing has been published, and only when settling for a mode being entered or a configuration being replaced. An unbounded call on the keystroke path is a violation whether or not it carries a deadline.
- **The pre-activation cursor sync** (`syncCursorPosition`, `validation.go`) is the one exec under the lock.
  - On Hyprland it shells out, bounded by `cursorSyncTimeout` and killed on expiry, with a `WaitDelay` pipe guard (`compositorcli.QueryContext`).
  - On sway and niri it runs a layer-shell discovery bounded by its own poll count.
  - Under GNOME it runs an XWayland query bounded by `xwaylandDiscoveryTimeout`.
  - A new exec under the lock needs a bound the callee enforces and a kill on expiry. A timeout alone is not enough.

### Captures under the lock

Hints activation and refresh, a monitor move, a screen change and vim's fast reads capture the screen under `h.mu`. A snap captures under `snapMu`. Requesting capture consent always runs on a goroutine, because it waits on the user (`ports/system.go`).

- **Linux:** a capture takes `screenCastState.mu` (KDE) with **TryLock** and fails loudly instead of waiting, because the consent path holds it while KDE's dialog is up. `CheckScreenCapturePermission` reads an atomic, so it returns true as soon as consent is granted.
- The Linux frame read then runs inside the overlay's `renderMu` hold (`Manager.hideForCapture`). So `screenCastState.mu` sits above `renderMu`, and a keystroke's draw (and on Wayland the keyboard poller) waits for a capture in progress. Under `renderMu` the capture takes only the X11 error trap and its own Wayland or PipeWire connection.
- **Windows:** `captureMu` is held across excluding Neru's windows from capture, at most one `DwmFlush` when one is visible, and the `BitBlt`. `affinityMu` sits below it. The affinity calls reach windows owned by the overlay UI thread without waiting on it (`TestCaptureScreenRegion_NoOverlayWait`).
- **macOS:** the vision bridge's `contentLock` (`vision_darwin.m`) is held across a pointer read or swap. The adapter turns the context deadline into a millisecond timeout, because the bridge cannot read a Go context.

### Vim mode

Vim reads text under `h.mu` on activation, on `Ctrl+L` and after each edit, undo or click (`ReadLines`, bounded by `HintTimeout` across capture and recognition). Every fast read records its frame in the vision adapter's `lastRead`, whose mutex is a leaf held across a pointer swap.

- **Waits a keystroke makes under the lock, each bounded:**
  - `vimClickSettle` (60 ms) after a caret click
  - the smooth-cursor glide before a click at the cursor (`vimGlideLimit`, 1 s)
  - up to `vimMaxClicks` (3) clicks, `postActionSettleDelay` (75 ms) apart
  - `vimSettleDelay` (80 ms) before a re-read
  - an edit across lines, polling the changed line until it shows (`vimAwaitLine`, `vimLandLimit`, 1 s)
- One edit command is capped at 64 places and 2000 keys (`errVimTooBig`). A key queues at most `vimMaxActs` (8) actions.
- **The accurate read and the icon pass run on a goroutine.** They re-enter through `outer.applyVimRefine`, which drops a read for a closed session (`TestSimulation_VimStaleAccurateRead`).
- On macOS the accurate read runs in a helper process (`neru read-text-lines`). Vision compiles a model per script for seconds, and every other read in the process would wait on it, including a fast read under `h.mu`.
- The refine first waits for `VisionPort.PrepareAccurateRead`. `startRefine` calls it under `h.mu`. It is an atomic swap that starts at most one goroutine (`TestSimulation_VimPreparingNotice`). The wait ends through `outer.endVimRefineWait`.
- **A newer screen cancels an accurate read in flight while it is preparing or younger than `vimRefineLetFinish`** (1.5 s, `TestSimulation_VimAccurateReadScrolled`). An older read finishes and its result is dropped. The read for the current screen starts once it is done (`TestSimulation_VimSlowAccurateRead`). Every cancel under `h.mu` only closes a context.
- **A scroll does not read under the lock.** It scrolls, marks the text stale and moves the frame by how far the scroll moved the text (`moveVimFrame`). Then it starts a read off `h.mu` (`ReadLinesOnceChanged`) that is applied through `outer.applyScrolledVim`. The next scroll and `Exit` cancel it (`TestSimulation_VimScrollRunEnd`, `TestSimulation_VimEscapeCancelsRead`). A scroll key within `vimScrollSettle` (150 ms) of the last scroll is dropped (`TestSimulation_VimFastScrollRepeat`).
- **A key that acts on stale text reads it itself under `h.mu`** (`TestSimulation_VimKeyAfterScroll`). It cancels the scrolled read and first waits for it to stop capturing (`stopScrolledRead`), because a canceled capture can still hold KDE's screen-cast session. The wait is safe because the goroutine closes `readDone` before it takes `h.mu`. It lasts one capture or recognition step.
- `Exit`, a refresh and the end of a mapping wait the same way. The next scroll's read waits off the lock for the read it replaces (`TestSimulation_VimOneScrollRead`).
- **Linux:** a vim key feed and the edit check (`CanEdit`) take the keyboard yielder's `keyboardYielderMu` (read, across a pointer copy). On X11 they hand each key to the tap goroutine through `yieldCh`. That is bounded, because the tap goroutine never takes `h.mu`. It handles a yield while it holds the keyboard and while it waits to take it back, and gives up when its run ends. On Wayland a feed also takes `feedKeymap` (platform/linux), a leaf below `h.mu`. Under it the feed dispatches queued compositor events without blocking, compiling a new keymap when one arrived, and never connects. The first feed after launch also waits once for the compositor to add the uinput keyboard (`uinputKeyboardSettleDelay`, 100 ms).
- On Linux yomi loads its engine once behind a `sync.OnceValues` (`vision/yomi_linux.go`). The first read may wait on it under `h.mu` while the models load (20 to 50 ms, once per process). After that a read takes no lock another read waits on, so the read off the lock and a fast read for a key run side by side.
- The Linux settle probes capture with the overlay up (`CaptureScreenRegionWithOverlay`). They read the overlay's rectangles through `OwnWindowsDrawnOn`, which takes `renderMu`.
- **Windows:** each OCR engine runs on its own worker thread (`platform/windows/ocr.go`). Fast reads, hints and the scrolled read share the profile worker. A read queued behind another stops waiting when its own context ends. A read the worker has taken cancels its recognition the same way. The accurate read uses two other workers, so it never queues ahead of a fast read.
- **macOS:** copy_text's second look at a hint (`ReadText`) runs off the lock. `HintTextToCopy` releases `h.mu` before calling it, and its fast path takes `readTextMu` with TryLock.

## Rules

- **No method releases a lock it did not take.** The method that took a lock releases it with `defer`, and `internal/architecture/mode_lock_release_test.go` enforces the shape. Never unlock mid-method to make a blocking call safe. Instead, either:
  - compute a plan under the lock and run it after release, as `planIndicatorTick` and `pollIndicatorsOnce` do, or
  - hand the blocking call to a goroutine that re-enters through the outer locked surface, guarded by the mode-session token (`requestScreenCapturePermissionAndResume` in `hints.go`).
- **Mode-lifecycle dispatch takes `h.mu` once** (ADR 0004). Reading the active mode, selecting the implementation and calling it happen in one hold. So **an implementation must not re-check the active mode**. `refreshActiveModeForMonitorMove`, `RefreshActiveModeForThemeChange` and `RefreshActiveModeForScreenChange` follow this. The screen-change dispatch handles idle inside the same hold. Resizing is what brings the overlay up, and a display change with no mode open must leave it hidden.
- **Everything the handler holds is reconfigured through `Handler.UpdateConfig`**, which runs `updateComponentConfigs` inside its hold. The grid manager has no lock and is read on every keystroke. A reload that reconfigured it from the app layer was a data race (#1277). New handler-held state derived from config is reconfigured there or not at all. `TestSimulation_ConfigReloadGridRace` (`internal/app`) is the `-race` regression, so `go test -race ./internal/app/modes/` alone does not run it.
- **A mode-to-mode transition hands the keyboard over and does not give it back.** `exitMode` releases the capture, because that is what returning to idle means. An activation entering from another mode calls `exitModeForTransition`, the same teardown without the release. It is written as `defer h.exitModeForTransition()()`, so it exits now and releases at return only if no mode was entered. Releasing in between opened a window, as long as an activation, where keys reached the focused app as text.
- Scroll and declared modes use `cleanupForKeymapModeTransition`, which also keeps the keyboard. A key the tap reads after the activation holds `h.mu` goes to the new mode. On the abandon path buffered keys are discarded, a trade-off documented on `releaseKeyboardIfNoModeEntered`.
- `TestModeTransitionDeferRelease` and `TestModeTransitionReleaseViaExit` (`internal/architecture`) fail on any other shape. `TestExitModeForTransition_Keyboard` and `TestReleaseKeyboardIfNoModeEntered` cover the pair. `TestSimulation_ModeSwitchKeyboard`, `TestSimulation_KeyDuringModeSwitch` and `TestSimulation_AbandonedModeSwitch` (`internal/app`) cover the journeys.
- **State a focus change moves is settled on a read, except the event tap's passthrough lists, which are pushed** (ADR 0005). The passthrough lists decide whether a chord reaches Neru at all. Waiting for the next keystroke would mean waiting for one that already went to the app. `handleAppActivation` (`app/lifecycle.go`) starts `RefreshPassthroughForFocusedAppChange` (`passthrough.go`) on a goroutine. It never runs it inline from the watcher callback, which on macOS is the main queue. Anything else a focus change moves is settled on a read or pushed through a goroutine.
- **Nothing holding the event tap adapter's `mu` may wait on anything that takes `h.mu`.** `Adapter.Destroy` marks itself destroyed under `mu`, releases it, and then tears the tap down. Every backend's teardown waits for its key dispatcher to drain into `HandleKeyPress`. After that, every method that drives the tap no-ops. `PostModifierEvent` and `SetKeyboardLayout` take no lock, because neither reaches the capture handle. `TestAdapter_DestroyDrainUnlocked` checks it, and each backend keeps a `TestEventTap_DestroyInFlightKey`.
- **Two hotkey tables are in force while a mode is open, read in this order:** the mode's own `[<mode>.hotkeys]`, then the global `[hotkeys]` chords it does not bind (`settledKeymaps`, Phase 2b in `handleHotkey`).
- The fallback exists because on Linux the capture is exclusive, so nothing else can run a global binding while a mode is up. On macOS and Windows the tap hands a registered chord back to the backend (on Windows, only one that is physically pressed). The binder gives the mode's binding precedence through `ModeHotkeyOverride`. Between them, one mechanism sees any press.
- The taps get the set that registration actually accepted (`PublishRegisteredHotkeys`), so a refused chord is dispatched, not dropped. **Only modifier chords and function keys fall back** (`Keymap.ModeFallback`), because any other bare key inside a mode is the mode's input.
- **Both tables settle together, once per keystroke** (`settleKeymaps`). The global half's chords join the passthrough blacklist (`syncModifierPassthrough`).
- `TestHandleKeyPress_GlobalChordUnbound`, `TestHandleKeyPress_ModeBeatsGlobal`, `TestHandleKeyPress_GlobalBareKey`, `TestHandleKeyPress_GlobalFunctionKey`, `TestSyncModifierPassthrough_Global`, `TestSimulation_GlobalHotkeyToggleOther` and `TestSimulation_GlobalFunctionKeyInMode` cover it. `--toggle` depends on whether the mode is active, never on how the user got there.

## Modes and the optional-extension contract

The `Mode` interface is `Activate(modecmd.Activation)`, `HandleKey(string)`, `Exit()`, `RefreshForMonitorMove(context.Context, image.Rectangle)`. Each mode is a separate type that embeds `baseMode` (`base.go`) and implements all four, with no shared fallback. Add a `var _ Mode = (*XMode)(nil)` assertion and register in `newModes` (`handler.go`).

`Handler.ActivateMode` is the activation entry point. `ActivateEnabledMode` runs the same body for a caller that reports a disabled mode. Monitor-move refresh is core because every mode takes part. Even scroll, which draws nothing, has to switch the overlay back to the mode its indicators name.

Behaviour only some modes have is an **optional extension**, never an arm of a switch over `domain.Mode`. An extension is a narrow unexported interface in `extensions.go`, named for what it does. It is reached through `activeModeExtension[T]` with a comma-ok assertion. Do not call these capabilities, since that word names the platform capability matrix.

`TestModeHandlerNoModeSwitch` (`internal/architecture`) fails on a switch over a `domain.Mode` constant. `exhaustive` would pass a complete switch that lists every constant with empty arms for the modes that do not take part. Each of its exemptions carries a reason, and `TestModeSwitchExemptions` fails on one that no longer names a switch.

- Each implementer declares what it carries with a `var _ <extension> = (*XMode)(nil)` assertion beside its `var _ Mode` one. A signature drift then fails the build, instead of silently dropping the mode to the not-implemented path.
- **A getter's absence is silent and yields the zero value. An effect's absence logs at debug** through `activeModeEffect`, naming the mode and the axis. An absent effect is a key that did nothing, and a log must be able to explain it. Input editing, bisecting, theme-change refresh and screen-change refresh are the effect axes. Cell navigation is an action reached through `activeModeExtension`, so its absence is silent. The axis names are the `extensionName` constants, shared with the matrix rows.
- Carrying an axis and doing nothing in one of its methods is different from not carrying it, and stays silent. `HintsMode.ResetInput` is empty because hints has no input to clear, yet hints handles backspace. Say which case it is in the method's doc comment.
- `TestModeExtensionMatrix` (`extensions_test.go`) iterates the handler's live mode map and fails until each mode's row states every axis. Add a new extension to `allExtensions` there. **If that test stops catching a missing axis, the extension model is unsafe. Fix it before adding another axis.**

Concurrency-sensitive changes need a test that fails under `-race`: `go test -race ./internal/app/modes/`. Run the `deadlock-reviewer` agent on the diff before opening a PR.
