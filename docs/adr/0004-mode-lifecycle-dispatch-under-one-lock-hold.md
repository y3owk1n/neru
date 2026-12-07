# Mode-lifecycle dispatch runs under one lock hold

**Status**: accepted

After a monitor move, putting a mode's **Frame** back on screen was a switch
over all five modes in `internal/app/modes/monitor.go`. It was dispatched
*unlocked*. Every arm was a `*Handler` method that took `h.mu` itself and then
re-read the active mode as a TOCTOU guard. The mode could have been exited
between the switch reading it and the arm acting on it. The cursor warp in
between is animated, and a user can press escape during it. That made five
arms, five guards and five lock acquisitions for one decision. A reader could
not tell which of the guards were needed.

We decided that monitor-move refresh becomes the fifth method on the core
`Mode` interface. The dispatching entry point takes `h.mu` once, reads the
active mode once, selects it and calls it. It is core and not an optional
extension because all five modes take part. Even scroll, which draws nothing,
has to switch the overlay back to the mode its indicators name.

The locking change is part of the same decision, so it has no ADR of its own.
Mode implementations are built on `*handlerState`, which has no mutex and
cannot reach the locking methods. That is the compiler-enforced split the area
guide describes, and this work does not touch it. So once a refresher becomes
a mode method, the lock has to move up to the caller. The five re-checks then
guard a window that no longer exists, and they are deleted.

We checked this against the one hazard. `moveCursorToMonitor` clears, warps,
then redraws. `clearFrameForMonitorMove` takes and releases `h.mu`.
`MoveCursorToPointAndWait` runs the animation and `WaitForCursorIdle` with no
handler lock held. Only then does the dispatch take `h.mu`. So a single hold
across the dispatch does not span the animation, and the rule against holding
`h.mu` across blocking calls still holds.

The macOS `dispatch_sync` that hides the monitor picker's panels is not newly
reachable either. The clear before the warp already took them down and reset
the adapter's drawn flag. The `ShowFrame` on the other side finds nothing to
hide, and the picker's own frame skips that branch by design.

## Considered options

**Keeping the refreshers as `*Handler` methods and dispatching through a
registry that is not the `Mode` interface.** This option keeps today's locking
exactly. Each refresher keeps taking `h.mu` itself, the five re-checks stay,
and nothing new comes under the lock. Rejected. It keeps the code local, but
the price is a second dispatch mechanism beside the mode map. Deepening `Mode`
exists to remove that kind of duplication. Nothing would check that every mode
is in the registry. With the `Mode` interface, a missing implementation is a
compile error.

Worse, it makes the five guards permanent. Each entry would still re-read the
mode it was just selected by. A reader could not tell a guard that closes a
real window from one that defends against a race the caller already
prevented. This ADR exists for a future reader who finds five guards deleted
in the history. They were removed because the window closed, and not because
someone judged the race unlikely.

**Widening the lock to `MoveMonitor` itself**, one hold across clear, warp and
redraw. Rejected on the rule above. It spans the animated cursor move and the
idle wait after it, and `h.mu` must not be held across that blocking call.

**Locking once around the existing switch and leaving the arms where they
are.** Rejected as a half-step. The arms are `*Handler` methods that lock, so
this is only sound once they have moved onto `*handlerState`. After that, the
switch does by hand what the mode map already does. It also keeps mode
knowledge in a switch that the modes work is meant to delete.

## Consequences

- **The five TOCTOU re-checks are gone.** The mode cannot change between being
  chosen and being used, so an implementation must not re-check it. The `Mode`
  method's doc comment says so. The guard looks reasonable on its own and
  would be added back otherwise.
- **A mode that changed during the warp is now refreshed. Before, nothing
  was.** This is the one behaviour difference. It follows from deleting the
  guards, not from the lock. Say the user leaves hints and opens grid while
  the cursor is still moving. The old dispatch had already chosen the hints
  arm. That arm found grid active and did nothing, so grid stayed sized for
  the display the cursor left. The new dispatch reads the mode after the warp
  and refreshes grid for the display the cursor is now on, which is what the
  user is looking at. On the warp-failure path the same applies with the
  source display, which is also where the cursor still is.
- **Hint regeneration on this path moves under `h.mu`.** It is the only work
  newly inside the hold, and it is not a new *kind* of work. The activation
  path and the screen-change path both walk the accessibility tree under the
  same lock. In return, a real data race is gone. The old dispatch read the
  session's filter roles, strategy and label-direction overrides with no lock
  held, while a concurrent mode exit reset them.
  `TestRefreshActiveModeForMonitorMove_Lock` checks this. It fails under
  `-race` against the dispatch this ADR replaces.
- **The hold is now as long as the slowest refresh**, so that refresh needed a
  bound. The hints walk gets the same `HintTimeout` budget the activation path
  gives it. The context a `move_monitor` step arrives with has no deadline of
  its own. Without the bound, an accessibility tree that never answers would
  hold `h.mu`, and every keystroke with it, indefinitely.

  The screen-change refresh has the same unbounded context today. It is left
  alone here, because it is not this change's hold. It should be bounded when
  those refreshers move under one hold too. *(#1232 made that move without the
  bound, and #1243 added it. The resulting rule lives in the modes area
  guide.)* No keystroke runs this path. Only `move_monitor` reaches it, so the
  latency budget `AGENTS.md` protects is untouched.
- **Idle is handled by absence, not by an arm.** `domain.ModeIdle` has no
  entry in the handler's mode map. A monitor move with nothing open draws
  nothing, the same as the deleted `case domain.ModeIdle` did.
- **`exhaustive` no longer covers this dispatch site.** The compiler does
  instead. A mode that does not implement the method does not satisfy `Mode`
  and cannot be registered in `newModes`. That is a stronger guarantee than
  the linter gave. It is why monitor move is core and not optional. An
  optional extension would have let a mode fall silently into the
  not-implemented branch.
- **The screen-change and theme-change refreshes keep their guards**, and
  those guards are still needed. They are still `*Handler` methods called from
  the app's screen-change goroutine. That goroutine snapshots the active mode
  without holding `h.mu`, so the window they close is real. They become mode
  behaviour in a later change. Their guards go the same way as this one's
  when the dispatch that selects them takes the lock.
