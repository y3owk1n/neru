# The focused app is published, not polled

**Status**: accepted

To resolve a per-mode hotkey, the handler asked the operating system which
application is focused. It did this on the keystroke that needed it, with
`h.mu` held (`app/modes/key_dispatch.go:141-144`, `handler.go:429-442`). On
macOS that is `AXUIElementCopyAttributeValue` against the system-wide element
(`accessibility_element_darwin.m:25-48`). That is a message to another
process. The repo never calls `AXUIElementSetMessagingTimeout`, and the client
discards the context it is given (`accessibility/native/client.go:78`).

We decided that the app watcher **publishes** the focused app into a cell that
the mode handler holds. The [[Keymap]] is the set of bindings in force for the
current mode, with that app's overrides applied. It is **settled** when the
mode, the focused app or the configuration changes. A keystroke reads a
keymap. It never builds one, and it never asks the operating system anything.

The line this draws is the part worth recording. The obvious reading is "no
accessibility work under `h.mu`". That is false here, and ADR 0004 makes it
false on purpose. The activation path and the screen-change path both walk the
accessibility tree under that lock. The line is **a one-shot the user is
waiting on may block under the lock, and a keystroke may not block at all.**

A person who pressed the hints hotkey is waiting for hints. A walk that stalls
shows up as the thing they asked for being slow. A person typing a hint label
is not waiting on anything. The same stall there freezes the daemon, mode exit
included, since exit takes the same lock.

## Considered options

- **Bound the query with a context deadline.** This was the first idea, and it
  does not work. The client discards the context before the C call, so a
  deadline has nothing to check between itself and the thing that blocks. ADR
  0004's `HintTimeout` works only because `darwin/tree.go` checks `ctx.Done()`
  between nodes. It bounds a walk, never one message. A real bound needs
  `AXUIElementSetMessagingTimeout` in the darwin bridge. That changes every
  accessibility call in the process, and it is filed separately.
- **Memoize inside the accessibility adapter.** This is the smallest diff, and
  it makes every caller faster without any of them asking. Rejected, because
  `hints.go:157` and the scroll and hint services need a fresh answer at
  activation. A cache behind a port method changes what they get without
  changing what they say. The staleness belongs to the keymap, which can state
  it, and not to the port.
- **Settle synchronously from the watcher callback.** Rejected on the locking
  contract. `Watcher.dispatchAppEvent` calls its callbacks inline under
  `w.mu.RLock()`, and on macOS the notification arrives on the main queue.
  `internal/app/modes/AGENTS.md` records that the `dispatch_sync` in
  `clearFrameForMonitorMove` is safe only while nothing on the main queue
  takes `h.mu`. So the callback publishes into an atomic cell and takes no
  lock. The handler settles lazily inside a locked entry point it was going to
  enter anyway.
- **Defer the update to mode exit, as the global hotkey path already does.**
  `handleAppActivation` defers hotkey *registration* during a mode
  (`app/lifecycle.go:301-309`), and copying that would have been free.
  Rejected. The stated reason for that deferral is re-entry during OS hotkey
  registration, and settling an in-memory keymap does not do that. It would
  also break the case per-app hotkeys exist for: passthrough out of a mode
  into another app, followed by more navigation.
- **Normalize hotkey tables at config load, as a separate earlier change.**
  Rejected once we read the pipeline. `loader/load.go` has no derivation step,
  so this would add one. It would have to run on every path that builds a
  `Config`: the loader, `DefaultConfig()`, `config set` and every test
  literal. Otherwise key matching differs between a loaded config and a
  default one. The normalized index has one hot consumer, and the keymap
  already exists to hold it.

## Consequences

- **Staleness is bounded by watcher latency, and that is a real bound only
  where a watcher exists.** darwin and Linux have one. Windows and `other` get
  an empty `platformStartWatcher()`, so there the keymap settles by asking.
  (Windows has since gained a watcher, #1572. The reasoning below still holds
  for `other` and for the pre-watcher ask.)

  Asking is affordable there. `FocusedApplication` on Windows is
  `GetForegroundWindow` plus `GetWindowThreadProcessId`
  (`platform/windows/win32.go:351-366`). That is local and cannot block on
  another process. The hazard this ADR removes is specific to cross-process
  accessibility. Cross-process accessibility is also specific to the two
  platforms that can be told about focus instead of asking. One `resolveFocusedApp` covers both. It reads the
  cell when the cell is fed, and asks when it is not.
  `docs/reference/platform-support.md` gains the row.
- **Publishing only works while something is listening, so the daemon's
  startup order started to matter.** Polling recovered by itself. Whoever
  asked got an answer, however late they asked. A publication has one
  delivery and no retry. A watcher started before `App.Run` registers its
  activation callback drops what it reports.

  On Linux the watcher samples once as it starts and then reports only
  changes. The lost sample is not reported again until the user switches
  application. Until then the keymap settles by asking, which is what this ADR
  set out to avoid. Per-app overrides bind to whatever was focused when the
  mode opened. #1348 is that bug. `app/lifecycle.go` registers before it
  starts, and the simulation journey checks the order.
- **`handlerState.focusedBundleID` is deleted.** Leaving it would leave the
  regression possible. With it gone, the only way to learn the focused app
  inside the handler is the published cell. Callers that need a fresh answer
  call the service directly with their own context, as `hints.go:157` and
  `hints_debug.go:33` already do.
- **Things that cannot tolerate stale data will reach for the cell.** This is
  the trap, and it is why this is written down and not left to the diff. Once
  one consumer reads "the focused app" from a cell, the next one will too,
  including ones that must not. The cell is named and documented for the
  keymap. A consumer that needs the current answer asks the port.
- **The keymap is what makes this more than a cache.**
  `syncModifierPassthrough` merges the same bindings twice more
  (`passthrough.go:45,106`) on the same triggers. Those reads now come from
  the settled keymap. Without the keymap you lose the single answer to "what
  is bound right now", and not only some speed.
- **The claim is reliability, not measured latency.** The change removes a
  call with no upper bound, on a path that holds the lock every other path
  needs. How many microseconds it also saves is unmeasured. The change ships
  with a benchmark and a harness assertion that a keystroke inside a mode
  makes zero focused-app calls. It does not put a number in the subject line.
