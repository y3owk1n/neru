# Overlay adapters — contracts

These rules fail silently at runtime, not at compile time. Read them before editing. `internal/app/modes/AGENTS.md` covers the mode handler's side of the locking (what it draws while holding `h.mu`).

## Threading and locks

- **A draw may block, and each backend serializes differently.** Callers assume the blocking case.
  - macOS copies what it was handed and returns with a `dispatch_async` to the main thread.
  - Linux holds `renderMu` across the whole Cairo/X11/Wayland paint, because those calls are not thread-safe (`linux/manager.go`).
  - Windows holds `renderMu` while it queues commands. `Flush` hands the frame to the overlay UI thread, where frames that pile up coalesce (`platform/windows/overlay.go`).
- **The mode handler draws while holding `h.mu`, so `h.mu` before `renderMu` is a real edge.** It is safe only while the reverse never happens. Nothing holding `renderMu` may call into the app layer or publish to a subscriber that takes `h.mu`.
- **No draw a mode reaches may wait on the macOS main queue.** A mode exit joins the indicator poller while holding `h.mu`, and the main queue stops before shutdown finishes. Only window creation and release still `dispatch_sync` (`NeruCreateOverlayWindow`, `NeruDestroyOverlayWindow` in `overlay_darwin.m`). No mode reaches either. Keep it that way.
- **Linux lock topology.** The manager owns `renderMu`. Animation goroutines take it on every frame through `sharedOverlay`. The mouse-action indicator has its own window and X11/Wayland connection, guarded by `indicatorMu` / `indicatorRenderMu`. It must not share `renderMu`.
- **Canceling a Linux animation happens outside `renderMu`** (#1490). `cancelAnimation` waits for a goroutine that takes `renderMu`. So every manager method that stops one calls `cancelBackendAnimation` before taking the lock. It then re-reads the backend pointer under the lock, because a `Destroy` can run in between. A repaint inside a backend must not reach `clear()`, which starts with that cancel. Repaints clear through `surfaceClear`.
- **A Linux screen capture runs inside one `renderMu` hold.** `Manager.hideForCapture` clears the part of the surface the capture covers and takes down the indicator badges inside it. It waits for the compositor, runs the capture and puts the pixels back, so no draw shows up in the captured frame. If nothing it drew is inside the capture, it clears nothing, which keeps vim's status bar up. The capture under it never reaches the overlay or the app.
- **The Windows recursive-grid transition** is a goroutine that takes `renderMu` per frame (`windows/transition.go`). Every draw that repaints the surface cancels it under the lock first, without waiting for it.

## The Linux backends

- **Shared code never touches cgo** (#1177). Layout, animation, offsets and labels live once on `sharedOverlay`, and the recursive grid zoom's state and math in `recursivegrid.Zoom`, which Windows shares. What differs per backend goes behind the `overlaySurface` interface (`overlay_shared_cgo.go`): buffers, scale, window lifecycle, the draw primitives, the badge slots and `alive()`. Primitives take Go types and do their own C marshaling, including CString lifetimes.
- **The exported methods live on `sharedOverlay` and are promoted into `x11Overlay` / `wlrootsOverlay`. The manager's nil check is what makes a call safe** (ADR 0010). A promoted method called through a nil backend pointer panics before any guard inside it runs. Every dispatch in `linux/manager.go` nil-checks the pointer first and reads it once. Deleting one of those checks turns a silent no-op into a crash.
- Most promoted methods also guard with `drawable()`, which checks that a surface is wired and still `alive()`.
- **The `!cgo` twins keep their methods per backend.** Their constructors always return nil, so every body is written to run on a nil receiver.
- **`Get()` never returns a typed nil** (`backend_linux.go`). Otherwise every `!= nil` guard downstream passes.

## Coordinates

- **`originOffset` applies to coordinates that arrive screen-local, and only on Linux.** Grid, recursive grid, bisect, hints, vim, the grid pointer and the hint search badge get it. Absolute draws do not: the indicator badges, monitor-select and the click indicator. The source of the coordinates decides it, not whether the thing drawn is a badge.

## Styles and components

- **`StyleResolver` (`style.go`) is the only place drawn styles are built from config and theme** (#1207). It resolves on a config reload or a theme change, never per draw. Read a style through `overlay.ResolvedStyle(source)`. A `BuildStyle` call anywhere else brings back the fan-out this replaced, and a missed call site leaves an overlay in the old theme's colours.
- `Apply` is also the one notification that hands a new configuration to the render components, as one `ConfigureComponents` call.
- **A font family from the resolver is already resolved** through `ports.ResolveFont` (#1305). That includes the virtual pointer's family, sent as `manager.PointerAppearance`, and monitor-select's subtitle family. The subtitle's "unset means the label's" fallback applies before resolution. No render component resolves a family it was given. The Linux and Windows indicator badges still resolve their own on each draw.
- **`PointerAppearance` holds every settled pointer value** (#1337): family, char and size, with `buildVirtualPointerStyle`'s fallbacks to `●` at 8pt. It goes into the configuration handed to the grid, recursive-grid, bisect and virtual-pointer components. Set a pointer default there and nowhere else.
- **Outside the resolver:** the mode-indicator and sticky-indicator overlays, and the darwin virtual pointer, hold their own `ThemeProvider` and resolve colours at draw time. The click indicator's style is built in `app/services/action_service.go`.
- **The overlay builds and keeps its own render components** (#1209). `Base.BuildComponents` (`manager/components.go`) builds them from a `ComponentSpec`. The backend's own `BuildComponents` supplies the window handle and headless flag, which a `Base` cannot see. It must nil-guard its receiver.
- A `Base` method cannot dispatch to a backend override, so darwin re-applies `UseVirtualPointerOverlay` after the build. A failed component is logged and left nil. The virtual pointer is the exception and fails the build.

## Frames

- **A mode hands over a Frame, and `Adapter.ShowFrame` (`adapter.go`) is the only place the window sequence runs:** resize to the active screen, show, switch, draw. `ClearFrame` is the only leaving half.
- `RedrawFrame` draws a frame already on screen and skips the window sequence. ADR 0003 rules out a `Show` per keystroke.
- **A Frame carries domain values only.** This package converts them to render models and applies the resolved style. `TestFrameDomainValuesOnly` (`internal/architecture/overlay_frame_test.go`) fails if a Frame field has a type from anything but the standard library or `internal/domain/`.
- **`drawsOnSharedWindow` returns false only for monitor-select.** Its panels are separate windows on macOS, and its Linux draw shows the spanning window itself. Scroll draws nothing and still returns true, because on Linux the indicator badges show only while the shared surface does.
- **Optional backend capabilities are reached by type assertion. Never widen the port for them.** `manager.MonitorSelector` (`Adapter.drawMonitorSelect`) and `manager.VimDrawer` (`Adapter.drawVim`) are the two. A backend without one reports `CodeNotSupported`, and the mode refuses to activate. Vim refuses before it takes the keyboard.
- **Vim's geometry exists twice.** Linux and Windows paint the layout `manager.LayoutVim` computes. Everything scales with the display (`manager.ScaleVimStyle`, `manager.VimScaler`). `LayoutVim` scales its gaps and corners, and the backends scale line widths. macOS lays it out in `NeruDrawVim`, whose literals mirror the constants in `vim_layout.go`. `TestVimLayoutMatchesDarwin` fails when one changes without the other. `buildVimStyle` resolves every colour, font and padding once.
- **The adapter keeps two pieces of screen state:** `subgridDrawn` and `monitorSelectDrawn`. A draw needs to know what an earlier call left. `ClearFrame` also takes the monitor-select panels down, since clearing the shared surface leaves them on screen.

## Grid surfaces

- **A grid draw clears the surface when the frame is coming up or a subgrid is on it.** The incremental path compares grids and cannot diff a subgrid away.
- A recursive-grid or bisect draw clears only on the transition, because the backend animates from the bounds it last drew. A fresh activation must not zoom out of the region the last one left, and a keystroke must.
- **An open subgrid is the whole grid surface, not a layer over the cells** (#1491). On Linux `redrawGrid` alone decides what that surface shows. It delegates to `paintSubgridSurface` while `currentSubgrid` is set, so the open, a narrowing key and a pointer move all produce the same screen.
- **A grid keystroke's changes stay plain calls, never a frame** (ADR 0003): `UpdateGridMatches`, `SetGridHideUnmatched`, `ShowGridSubgrid`, `UpdateGridPointer`. Recursive grid has no incremental path, so its keystroke hands over a frame.
- **`ShowGridSubgrid` also sets the pointer** (#1492). The key that picks a cell also moves the selection, and sending both separately repaints a Linux surface twice. On darwin `Base.ApplyGridPointer` puts the pointer on the render component after the draw.
- Linux and Windows implement their own `ShowSubgrid`, `DrawGridPointer` and `HideGridPointer`, because Go dispatches a `Base` call to `Base`, not to the override.
- **Grid mode's pointer stand-in is not an Indicator.** It is part of the mode's drawing. Off darwin no render component owns a surface. So the Linux and Windows managers keep the pointer state on the backend and paint it in the next repaint of the grid surface (#1463). Recursive grid's pointer is part of its frame, so the managers delegate that mode back to `Base`.
- **The leaving half cleans up what the update half left.** `ClearFrame` drops the hide-unmatched flag and the pointer after the clear, so neither paints. A grid coming back up is a transition that clears and redraws in full, so nothing else needs a reset on exit.

## Indicators

- **An Indicator is driven through the port, never through its render object** (#1208). `ShowIndicator` / `HideIndicator` / `ResizeIndicatorToActiveScreen` take a `ports.Indicator`. `manager.Base` resolves it and handles "never constructed" itself. The app side is one service per indicator in `app/services/{modeindicator,stickyindicator,virtualpointer}`, built on `app/services/indicator`.
- **On macOS each indicator has its own window. On Windows the manager owns the indicator windows** and the render components are stubs, so `windows/manager.go` overrides `HideIndicator` to hide the window.
- **On Linux an indicator is a badge in a separate surface** (`badgePrim`), so it never erases what the mode drew under it. `linux/manager.go` overrides `HideIndicator` to take the badge down.
  - On Wayland the badge is a `wl_subsurface` of the overlay surface. Two layer surfaces on one layer stack in whatever order the compositor picks.
  - On X11 it is a sibling override-redirect window, raised after the overlay's `XMapRaised` and hidden with it. A child window's pixels would replace the overlay's instead of blending over them. Without a compositing manager, a badge moving off the overlay exposes the overlay's background.

## Hints

- **Every hint search input anchor that `config.SearchInputPositions()` declares has a branch in `searchInputFrame`. Any other anchor is refused** (#1329). `DrawHintSearch` warns and returns `CodeNotSupported` before drawing. An empty position is refused too. The validator refuses it, so only an unresolved style can carry one.
- **On Linux and Windows the search badge is painted onto the shared surface over the labels** (#1458). Every search draw follows a hints draw, which clears the last badge. The Windows window keeps earlier draws across a flush that does not clear. The Linux manager remembers the rectangle it covered. Hiding the badge repaints the hints, because erasing that rectangle would erase part of the labels. A hints draw clears the whole surface and forgets the rectangle.
- **A hint placement with no branch is refused, not approximated** (#1331, #1333). `hints.ui.placement` is read in two functions only: `badge.ResolveHintOffset` (`render/badge/hint.go`) for Linux and Windows, and `hintPlacementValue` (`render/hints/overlay_darwin.go`) for macOS. Every value `config.HintPlacements()` declares has a branch in both.
- Any other placement warns and returns `CodeNotSupported` before a label is painted. The drawing code below takes only the resolved offset. The empty string resolves to `config.HintPlacementDefault`, because a style can reach an overlay before a configuration sets it.
- **A refused placement reaches the mode handler unwrapped.** Hints mode stays up with no labels drawn. The refusal clears nothing, so the last accepted draw still matches the screen and the incremental path's cache stays correct.
- **The hint geometry has one implementation**, `hints.StyleMode.Layout` (outline, badge and arrow), and so does the search badge's, `hints.SearchInputStyle.Layout`. It is untagged and built on `badge.PlaceHint` / `badge.HintRadius`, which are tested on every CI leg. Only the painting differs. Cairo draws badge and arrow as one outline. Win32 draws the arrow as a triangle over a border-coloured one.
- **Badge metrics are macOS's, in points.** Hint, indicator, grid label and search badges size through `render/badge` (`HintSize`, `SearchBounds`, `ScaledRadius`), and each backend passes its display scale. Configured padding and radius are points too. `TestBadgeMetricsMatchDarwin` fails when `overlay_darwin.m` drifts from them.

## Destroy and the port

- **`Destroy` is final** (#1515). `Adapter.destroyed` is set before the backend is released, and every port method no-ops after it. Drawing methods report success, because a mode exiting into a teardown is a race the shutdown won.
- The flag is an `atomic.Bool`. This adapter holds no lock and must not add one on the path every keystroke's draw takes. The release runs outside any hold, and a second caller waits for the first one's teardown.
- **`App.Cleanup` tears the event tap down first.** The tap's teardown drains its key dispatcher into the mode handler, which draws. `TestAdapterDestroy_BlocksPortCalls` checks the guard and `TestSimulation_ShutdownDrainsEventTap` (`internal/app`) checks the ordering.
- **`SetHiddenInScreenShare` arrives on a separate goroutine**, so it can be past the `destroyed` check while the release runs. On darwin `shareMu` is held across both `Manager.Destroy` and `SetSharingType`. Everything `SetSharingType` calls is a `dispatch_async`, so a teardown on the main thread cannot wait on it (`TestManager_DestroySharingRace`, under `-race`). On Linux `SetSharingType` is a no-op, and Windows keeps the flag in `platform/windows`.
- **The app reaches this package through `ports.OverlayPort`** (#1213). The startup phase also calls `BuildComponents` on the backend directly, and `Destroy` when that build fails.
- The composition root (`app/wiring.go`) is the only app file that imports this package. `internal/architecture/layering_test.go` fails on any other. `app.WithOverlayPort` replaces the port wholesale, and a session that brings its own port builds no backend.
- **The Linux keyboard grab is not on the port.** The Linux event tap reaches it through `Get()` and `manager.KeyboardCaptureController`, because only the tap knows whether the overlay is its only key source (#1938). The tap is the only caller of `Get()`.
- **`manager.Interface` is wide on purpose, and internal.** It is the contract between this adapter and its backends. Nothing outside this package implements it, and only the composition root names it.
- **`render/*` holds style and drawing only.** Per-mode state lives in `internal/app/components/`.
