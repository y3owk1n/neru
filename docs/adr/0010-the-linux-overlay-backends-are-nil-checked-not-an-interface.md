# The Linux overlay backends are nil-checked, not an interface

**Status**: accepted

`internal/adapter/overlay/linux/manager.go` is 1,251 lines with 52
`m.x11 != nil` / `m.wlroots != nil` checks. Counting the `== nil` forms and
the two lazily-built indicator overlays, there are 62. Almost every exported
method is the same three lines: guard one pointer, else guard the other.

The architecture review read this as two types with identical exported method
sets that no Go interface declares. It proposed declaring one.

Neither half is true. The sets are not identical. `x11Overlay` has `Scale()`
(`x11_cgo.go:65`), used at `manager.go:1015-1021`, because Wayland renders in
logical units and returns a hardcoded `1`. `wlrootsOverlay` has `startPoller`,
`setKeyboardCaptureEnabled`, `keyboardPoller` and `selectAvailableBuffer`, and
X11 has no equivalent for any of them. An interface would have four methods
that are dead on one side.

The second problem decides it. Both constructors return a raw `nil` when the
native call fails (`x11_cgo.go:48-50`, `wayland_cgo.go:56-58`). Assigning one
into an interface field gives a non-nil interface around a nil pointer, and
**all 52 guards pass at once**. This is not hypothetical. `overlay/CLAUDE.md`
names the same failure for the process-wide accessor. It is also why
`backend_linux.go:21-29` unwraps a nil instead of returning it.

So we decided that **the two Linux overlay backends stay concrete pointers
dispatched by nil-check, and the seam between them is `overlaySurface`.** One
consequence is worth recording because it looks like a mistake. The many
nil-checks in `manager.go` are the cost of a correctness property. They are
not an interface someone forgot to write.

The seam already exists and is already documented. `overlaySurface`
(`overlay_shared_cgo.go:29-76`) declares fifteen unexported primitives. Both
types satisfy it (`x11_cgo.go:58`, `wayland_cgo.go:68`), and its doc comment
states the design.

Everything above the primitives is the same for X11 and Wayland. It lives once
on `sharedOverlay`, which is 1,003 lines of already-deduplicated Go. The seam
is drawn where the two backends differ (buffers, scale and flush). It is
deliberately not drawn at the exported methods. This ADR extends that seam and
does not add a second one beside it.

## Considered options

- **Declare an interface over the exported set.** Rejected above for both
  reasons. Discipline cannot fix the typed-nil problem. The guards are spread
  over 52 sites in one file, and the failure is silent. It becomes a nil
  dereference inside cgo, not a Go panic with a useful frame. A rule that
  every constructor must return a non-nil value, or that the caller must
  convert to an untyped nil, will be broken once and not noticed.
- **Force the interface with no-op methods**, such as `Scale()` returning `1`
  on Wayland and an empty `startPoller` on X11. Rejected for the same typed-nil
  reason. It also turns a real asymmetry into a lie. Wayland has no scale to
  report and X11 has no poller to start, and a no-op says they do.
- **Leave the exported delegates as they are.** This is the status quo, and
  the previous rejection does not rule it out. Rejected because 13 of the 14
  duplicated exported methods contain no cgo call at all. Each is a nil-guard
  prologue plus one delegate into `sharedOverlay`. `x11_cgo.go:79-245` and
  `wayland_cgo.go:83-258` are 88.6% identical once the receiver type name and
  C symbol prefix are normalised. They are per-backend only because `raw` is
  `*C.NeruX11Overlay` on one side and `*C.NeruWaylandOverlay` on the other.
  One accessor method fixes that.

## Consequences

- `overlaySurface` gains an `alive() bool`. The fourteen exported delegates
  move onto `sharedOverlay` and are promoted into both types. They are `Hide`,
  `Clear`, `ClearRect`, `UpdateGridMatches`, `ShowSubgrid`,
  `SetHideUnmatched`, `DrawGrid`, `DrawRecursiveGridWithSubKeyPreview`,
  `DrawBadge`, `Flush`, `DrawMonitorSelect`, `DrawHints`,
  `DrawMouseActionIndicator` and `setOriginOffset`.

  `Show`, `Resize` and `Destroy` stay per-backend. Wayland re-runs buffer setup
  before showing. Layer shells auto-resize, so `Resize` is empty. Wayland's
  `Destroy` waits on the keyboard poller.
- `setRenderMu` and `setDisplayMu` were one operation under two names. Both
  forwarded to the same `sharedOverlay` setter. They are merged into
  `setRenderMu`, declared once beside the mutex it wires. This costs nothing
  and is required for the point above.

  The Wayland name recorded one fact, and that fact moves onto the surviving
  method where both backends can read it. The same lock serializes wl_display
  access against the keyboard poller, so it must be wired before that poller
  starts.
- The manager's guards stay. This ADR is what stops the next reader from
  removing them. Moving the delegates made the guards required instead of
  redundant, because calling a promoted method through a nil backend pointer
  panics on the promotion. So the count went *up*, from 52 to 55.

  `DrawHints` dispatched on `m.wlroots` without checking it. The two
  lazily-built indicator overlays were drawn on right after a constructor that
  can return a raw nil. All three used to be caught by the delegate's own
  nil-receiver guard, and that guard no longer exists.
- Roughly twenty exported `Manager` methods do nothing when no backend is
  attached. This looks like it goes against `AGENTS.md`'s rule that
  unsupported behaviour returns `CodeNotSupported` instead of a silent no-op.
  It does not break that rule. Every method that *has* an error to return does
  return it. That is five of five draws, checked by
  `stub_contract_test.go:35-129`.

  The rest are declared without an error by `manager.Interface`, and
  `ports.OverlayPort` declares `Flush()` without one too. Widening those
  signatures belongs to the architecture review's candidate 2 and ADR 0003's
  frame port, not to this decision.
- `NewOverlayManager` returns a nil `*Manager` for `linuxOverlayBackendUnknown`
  (`manager.go:129-131`). `Init` passes it straight out as a
  `manager.Interface`, without the unwrapping `Get` does (`backend_linux.go:13`
  against `:21-29`). Only 4 of 30 exported methods guard a nil receiver.

  This path is unreachable today. The unknown backend covers GNOME,
  wayland-other and no-display (`manager.go:716-718`). `platform.NewSystemPort`
  already refuses all three at the first step of daemon startup, so the daemon
  exits before an overlay exists
  (`docs/reference/platform-support.md:104-110`).

  It becomes reachable as soon as a compositor moves out of that bucket.
  COSMIC (#898) moved out as `wayland-cosmic` and took the wlroots layer-shell
  overlay backend, so the nil path stayed unreachable. GNOME was added without
  layer-shell and took the X11 overlay backend over Xwayland instead. The
  factory refuses a GNOME session that has no Xwayland, so the nil path is
  still unreachable. A compositor added with neither must fix `Init` in the
  same change.
- The shutdown race this decision was drafted beside is **fixed**, but not by
  this decision. Every call that cancelled an animation before taking
  `renderMu` used to read `m.x11`/`m.wlroots` beside the lock instead of under
  it. That raced the `Destroy` that sets both to nil under the lock, and losing
  the race dereferenced nil.

  #1419 routed all five through `Manager.cancelBackendAnimation`, which reads
  both pointers under `renderMu` and captures each *once*. It releases
  the lock before cancelling, because the cancel waits on a goroutine that
  takes `renderMu` every frame. Reading twice (once to nil-test, once to
  dispatch) is what made the nil test meaningless.

  `sharedOverlay.cancelAnimation` gained a nil-receiver guard in the same
  change. That guard is for consistency, not safety. The method is promoted,
  and a nil backend pointer panics on the promotion before any guard could
  run. So the capture is what does the work. `TestManager_DestroyCancelRace`
  tests it under `-race`.

  The original point still holds. It was a locking bug, not a bug in the
  dispatch shape, and moving the delegates neither caused nor fixed it.
- No new word enters `CONTEXT.md`. *Overlay* already names the thing, and the
  two backends are an implementation detail below the port. Naming them in the
  glossary would make the first entry that describes how something is built
  instead of what it means.
