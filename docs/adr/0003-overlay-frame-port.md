# The overlay port carries frames for transitions and calls for updates

**Status**: proposed

`ports.OverlayPort` declared 11 methods, but the mode handler does not use it.
`app/modes` and `app/render` talk directly to `overlay/manager.Interface`,
which has 39 methods. `app/component_factory.go` builds the adapter's render
components and injects them back through six `Use*Overlay` setters, matched
by six getters.

We decided to route modes through the port. The adapter builds the components
and resolves styles. Modes reach it only through a port that takes **frames**
for mode transitions and plain **calls** for incremental updates.

The hybrid is the part worth recording. A uniform declarative port is the
cleaner design, and transitions need it. The sequence `Show()`, then
`SwitchTo(mode)`, then `Draw…` is an ordering ritual repeated at thirteen
sites. Nothing checks that any of them gets it right. A Frame puts that
sequence in one place.

But `UpdateGridMatches` and `SetHideUnmatched` fire on every keystroke in grid
mode. `AGENTS.md` says plainly that slower key handling is a regression. This
project will not route the hot path through frame construction and
adapter-side diffing just to make the port uniform. So transitions are
declarative, because they are rare, depend on ordering and were duplicated.
Updates stay as calls, because they are hot, already narrow and already
correct.

## Considered options

- **Flat imperative port, one method per existing call.** Rejected on the
  deletion test. Delete it and call the manager directly, and nothing is lost
  but a rename. It moves the interface without gathering anything into one
  place.
- **Fully declarative port.** Rejected for the keystroke cost above, and not
  on design grounds. If the per-frame cost is ever measured and found
  negligible, revisit this ADR.
- **Widening `ports.OverlayPort` to cover what modes already do.** Rejected,
  because the port's width is the symptom. Two of its eleven methods were dead
  when this was decided. `Show` had no callers. `ShowGrid` hardcoded an
  alphabet and was reachable only through `GridService.ShowGrid`, which
  nothing called. Both were deleted in #1204, leaving nine.

## Consequences

- **Overlay component construction moves out of `app` and into the adapter.**
  Done in #1209. `manager.Base` builds the render components from a
  configuration and a theme provider, on the surface each backend declares.
  The six setters, six getters and `WindowPtr()` left the interface with them.
  No app package names a platform pointer type any more. The manager also
  hands those components a new configuration (`ConfigureComponents`), so the
  resolver notifies one place instead of six. `config + theme → style` got a
  single home earlier, in #1207.
- **Startup phases move.** Done in #1209. In `internal/app/new.go`, phase 4
  asks the overlay to build its components and phase 5 no longer registers
  them, so the two overlay phases became one call. The phases, their numbering
  and their individually-unwound cleanups are unchanged. The one failure that
  could fail phase 4 before still fails it.
- **Headless detection has a new signal.** Done ahead of the move in #1205.
  `component_factory_headless.go` asked `WindowPtr() == nil`. It then asked
  the overlay through the optional `manager.HeadlessReporter` capability,
  checked by tests on the no-op, macOS and Linux managers. With #1209 that
  file is gone. Each backend reports its own headlessness where it builds.
  Removing `WindowPtr` was the deletion this predicted.
- **The hybrid shipped as three methods, not two.** Done in #1210. `ShowFrame`
  is the transition. It runs `ResizeToActiveScreen`, then `Show`, then
  `SwitchTo`, then the draw. `RedrawFrame` takes the same Frame and skips the
  window sequence. The hint update callback fires on activation *and* on every
  narrowing keystroke, and a `Show` per keystroke is main-thread work this
  change may not add. `ClearFrame` is the leaving half. `Frame` is a sealed
  interface with one implementation so far, `HintsFrame`.
  `internal/architecture/overlay_frame_test.go` fails the build if a Frame
  field has a type from anything but the standard library or
  `internal/domain/`. The dead `ShowHints` and `Hide` left the port, along
  with the two service methods that were their only callers.
- **Both grid surfaces followed hints through the port.** Done in #1211.
  `GridFrame` and `RecursiveGridFrame` hold what each surface should show. The
  app-layer renderer in `app/render` was deleted with its last caller. The ten
  positional parameters of `DrawRecursiveGrid` became one frame built in one
  place.

  The hybrid held where it was predicted to matter. Grid's narrowing stayed on
  `UpdateGridMatches` / `SetGridHideUnmatched`, and a measurement now backs it
  (interleaved benchstat over the simulation harness: time unchanged at
  p=0.97, allocations identical). Recursive grid has no incremental path and
  repaints its whole surface per keystroke. It now boxes one frame per key.
  That is one extra allocation of 128 B, with no measurable time cost. This is
  the price this ADR said a fully declarative port would charge on every
  keystroke. It is paid only where the surface was already being repainted.
- **The update half widens and does not become a frame.** #1492 is the first
  time the imperative side of the hybrid hit the problem the declarative side
  solves by design. Grid mode's selection keystroke opens a subgrid *and*
  moves the pointer. On Linux both are painted into one Cairo target, so two
  calls meant two full repaints per key, including held arrow keys inside a
  subgrid. The frame path would have fixed it, and this ADR rules that path
  out here. So `ShowGridSubgrid` took the pointer as an argument instead, the
  way `RecursiveGridFrame` already held it.

  We measured it the same way as the previous entry, interleaved over the
  simulation harness (n=8, Apple M3). The selection keystroke's grid-surface
  updates went from 2 to 1 (p=0.000). Time and allocations were unchanged
  (~4.74µs to ~4.79µs, p=0.65, 18 allocations either way). Grid narrowing, the
  keystroke this ADR exists to protect, was unchanged again (~5.25µs both
  ways, p=0.80). So when a keystroke changes two things on one surface, widen
  the hot call. The frame path is still the wrong move.

  The leaving half took the matching share. `ClearFrame` drops what the update
  calls left behind. A mode resetting it by hand was repainting a surface it
  was about to clear.
- **The last two surfaces converted, and the mode handler kept one overlay
  reference.** Done in #1212. `MonitorSelectFrame` holds the displays on
  offer, and `ScrollFrame` holds nothing at all. Scroll is a mode the
  indicators name, not a surface with content. Entering it is still a
  transition, though, and expressing it with a Frame leaves one path from a
  mode to the screen.

  Drawing the picker stays an **optional capability reached by type
  assertion**. The assertion moved from the mode into `Adapter.draw`. There, a
  backend without `manager.MonitorSelector` reports `CodeNotSupported` and the
  mode refuses to activate. The port never grew a monitor-select method.
  `ClearFrame` takes the panels down as well as the shared surface. The panels
  are not drawn on it, and a caller that had to take half the picker down
  itself could leave it behind.

  `SetActiveScreen` and `Flush` went on the port for the two calls that were
  neither frame nor draw. Then `handlerState.overlayManager` and
  `handlerState.overlayStyles` were deleted. `setMode` went with them, because
  only realizing a frame switches the overlay to a mode now. The handler holds
  `overlayPort` and nothing else it draws through. The Linux keyboard-capture
  extension is still reached through the package singleton, and draws nothing.

  The window sequence is the one thing a frame varies, and only the picker
  varies it, because its panels are separate windows. Scroll draws nothing but
  still brings the shared window up. On Linux the indicators that name the
  mode show only while that surface does. Doing otherwise would put macOS's
  one-window-per-indicator model into shared code.
- **The hint search input went with hints.** Its geometry was computed in
  `app/modes` from configuration and handed over as a render model. It is now
  a `SearchInputLayout`, resolved with the rest of the Style and placed in the
  adapter. It is reached through `DrawHintSearch` / `HideHintSearch`. The IME
  field asks for its position through `HintSearchBounds` and does not compute
  the same rectangle a second time.
- **The boundary became the layering test, and the app stopped naming the
  overlay at all.** Done in #1213. `internal/adapter/overlay` left
  `sharedInfraPackages` in `internal/architecture/layering_test.go`, and the
  existing tests pass with only that data deleted.

  Four app-to-overlay calls that had been reaching past the port moved onto
  it: `ApplyConfig` and `RefreshStyles` (the one notification a reload or a
  theme change sends to the Style owner), `SetHiddenInScreenShare` and
  `Destroy`. As a result `App` holds one overlay reference where it held
  three, and `app.WithOverlayManager` became `app.WithOverlayPort`.

  Two things that were never overlay vocabulary moved up. The per-mode
  `Context` types sat in `render/{hints,grid,
  recursivegrid}` and knew no colour and no surface. They are now
  `internal/app/components/{hints,grid,recursivegrid}`. The render `Overlay`
  handles on the app's component structs existed only for three "was this
  built" guards in `app/lifecycle.go`. They are gone with the guards.

  The screen-change path lost its open-coded `ResizeToActiveScreen`, refresh,
  then `Show`. Hints and recursive grid now hand over a *transition* the way
  grid already did. The window sequence now runs in the same place as for
  every other transition.

  The Linux keyboard grab left the package singleton for
  `SetKeyboardCaptureEnabled` on the port. It is a plain method, not an
  optional capability. The adapter would have implemented the extension
  unconditionally, so asserting it would have declared nothing. The caller's
  existing gate on the event tap is what limits the behaviour to Linux. The
  real capability assertion stays where it means something, on
  `manager.KeyboardCaptureController` inside the adapter.

  **Amended (#1938).** The port method is gone. Its only caller was the
  indicator poller. On the Wayland fallback path the overlay's keyboard focus
  is the only key input, so when the poller released the grab, a mode's keys
  reached the focused app. The Linux event tap now controls the grab alone. It
  reaches the backend through `overlay.Get()` and
  `manager.KeyboardCaptureController`, because only the tap knows whether the
  overlay is its key source.
- **The no-op manager is gone from the shipped binary.** Its last production
  caller left with the last app-side user of the wide interface. The
  simulation harness was the reason it existed. The harness now implements
  `ports.OverlayPort` directly and records Frames, instead of overriding eight
  of thirty-nine manager methods.

  The cost is one assertion. The journeys can no longer read the resolved hint
  colours, because no resolver runs behind a fake port. They assert instead
  that the change reached the overlay: the reloaded config it was handed, and
  the re-resolution a theme change asked for. The colours are still checked in
  `TestStyleResolver_RefreshNewTheme`, one layer down, where they are
  produced.

  `manager.Interface` is still thirty-nine methods on purpose. It is the
  adapter-to-backend contract and out of scope here. The headless base that
  its tests build fakes on now lives in `headless_manager_test.go`.
- **The port's threading contract stays "may block, never call under
  `h.mu`".** Draws are `dispatch_async` on macOS and hold `renderMu`
  synchronously on Linux. This ADR leaves that asymmetry alone. Modes compute
  under the lock and draw after releasing it. That is what lets the three
  naked `h.mu.Unlock()` sites be deleted instead of moved. Making draws
  non-blocking everywhere would need a Linux dispatch queue and would change
  where draw errors surface. That is a separate decision.
- **Platform parity divergence is not addressed.** `Flush()` is a real flush
  on Linux and Windows and an empty no-op on darwin. `hints.ui.placement` is
  honoured on darwin and Linux but not Windows. `DrawRecursiveGrid` drops four
  parameters on Windows. A frame port makes these easier to express as
  declared capabilities. It does not declare them.
