# A bridge's interface is its headers, not its Go API

**Status**: accepted

`internal/adapter/platform/darwin` compiles roughly 5,400 lines of Objective-C
that no `.go` file in the package includes. These are `overlay.h` and its
3,920-line `overlay_darwin.m`, `monitor_select_overlay_darwin.m`, and the
`vision`, `textinput` and `keyfeed` pairs. There is also a `systray.h` whose
`.m` lives in `internal/adapter/systray/darwin` and `#import`s back out.

Fifteen packages reach that C through eighteen relative
`#include "../../platform/darwin/*.h"` directives. The architecture review read
this as a missing seam: a package whose own contents nothing consumes.

It is the opposite. A cgo package publishes two interfaces. For this one the
headers are the interface that matters, and `overlay.h` alone declares 31
entry points. The Go API is a *link edge*. Importing the package pulls its
compiled objects into the binary, whether or not any Go symbol is called.

Four packages state that edge outright: `app/modes/cursor_darwin.go:16`,
`adapter/textinput/textinput_darwin.go:28`, `adapter/vision/adapter_darwin.go:21`
and `adapter/keyfeed/keyfeed_darwin.go:15`. The third has the comment
`// ensure darwin CGo .m files are compiled`. Two more use a named import
(`accessibility/native/darwin`, `eventtap/darwin`).

The remaining eight include a header and reach the archive only transitively.
All of them are in the overlay render tree. They all arrive through
`overlay/render/overlayutil/native`, a three-function forwarding shim they do
not name. Nothing records this arrangement, and nothing checks it.

So we decided that **a bridge's interface is its headers. Its Go import is what
links them, and every consumer states that import directly.** One consequence
is worth recording because it looks like a mistake. A package that
blank-imports something it never calls is deliberate. It is not dead code.

The failure this prevents is an expensive one. Someone might refactor
`overlayutil` so it no longer needs `native`, which is a plausible and
well-meant change. Then the whole overlay render stack fails to link at once,
on macOS only. The undefined-symbol error names none of the eight packages
that broke. `cgo_includes_test.go:61-68` already names the same cost for the
other half of this boundary. `go vet` does not see it, and neither does the
cross-platform vet. It shows up as a red CI job minutes later.

The rule applies beyond macOS. `internal/adapter/platform/linux` has the same
shape, and the *Bridge* entry in `CONTEXT.md` is written for both.

## Considered options

- **Export `cgoSlot[T]`.** `platform/darwin/AGENTS.md` requires every C-to-Go
  callback to go through it. The type is unexported, so the fifteen packages
  that include a bridge header cannot follow the contract they are held to.
  Rejected because the contract is what is wrong.

  `cgoSlot` tracks *one long-lived handler per subsystem*. The C side passes
  no context. The `//export`ed function finds the process-global slot, and the
  generation counter invalidates on `Set`.

  The out-of-package case is a different problem.
  `NeruResizeOverlayToActiveScreenWithCallback` (`overlay_darwin.m:2274`)
  passes its context through two nested `dispatch_async` hops. So each
  *in-flight operation* needs its own identity. That identity is allocated on
  the C heap because Go's GC cannot see it. It also needs a timeout because
  the callback may never arrive.

  `overlayutil.CallbackManager` does that. `cgoSlot` cannot, because it has no
  per-operation identity to give C. Exporting it would offer eleven packages a
  tool that does not fit their case, and invite the wrong reuse. Instead the
  contract is restated as two named idioms, each with its stated domain.

  The fifteen figure counts the packages that include a bridge header. Six
  already import the bridge directly and could use an exported `cgoSlot`
  today. None of them wants it, which is the point.
- **Give every `.m` a Go wrapper in its own package**, so the package consumes
  what it compiles and the review's observation stops being true. Rejected on
  the deletion test. It adds a Go call layer between cgo and cgo. That gains
  nothing except the look of a Go-shaped API, and it would put the overlay's
  31 entry points behind a second set of 31.
- **Rename or absorb `overlay/render/overlayutil/native`.** Considered on the
  view that an import edge should not be filed as a utility package. Rejected
  on the facts. `overlayutil` has no build tag, so under the One Rule it cannot
  import `platform/darwin` at all. `native` is the build-tagged dispatch pair
  that `internal/adapter/platform/AGENTS.md` prescribes for that crossing, and
  `native_other.go:7` already says so. It is the prescribed pattern applied
  correctly, and it stays.

  **Amended.** Only the macOS render packages ever used the callback registry
  and the style cache, so those two files no longer need to be untagged. They
  are now `darwin`-tagged and call `platform/darwin` directly, and the `native`
  pair is deleted. Every render package already states its own link edge, as
  this ADR requires, so no package reached the archive through `native`.
- **Rely on the linker.** The status quo, rejected above. It works only while
  the accident keeps holding. When it fails, it reports the failure in the
  place least able to explain it.

## Consequences

- The eight transitive consumers gain a direct import of the bridge. A
  guardrail in `internal/architecture/cgo_includes_test.go` checks it. A
  package that includes a bridge header and has no native source of its own
  must import that bridge package. It sits beside
  `TestCgoIncludes_NativeBridge`, which checks where a header may be reached
  *from*. The new one checks that the objects behind the header are linked.
- `internal/adapter/systray/darwin` is the exemption. It shows that the rule
  is about linkage and not about includes. Its `.m` compiles in its own
  package, so it needs `systray.h` but not the archive. It does not reach
  `platform/darwin` at all. The exemption is encoded in the test, not
  special-cased.
- `platform/darwin/AGENTS.md` restates its callback contract as two idioms.
  Callbacks registered inside the bridge go through `cgoSlot[T]`. Callbacks
  that cross an async dispatch back into another package go through the
  callback registry. `cgoSlot` stays unexported.

  It is left unchecked on purpose. The old wording was reaching for a rule
  that no raw package var holds a C callback target. That rule is not
  statically checkable. Deciding which package vars are callback targets means
  following `//export` reachability. Every approximation of that either misses
  the case it exists for or fires on innocent vars. So the contract states
  this rule, and no test does.
- `callback_context.h` said its struct *"matches overlayutil.CallbackContext in
  Go"*. That was a layout kept in sync across the language boundary by a
  comment, with the two halves in packages that cannot see each other. It
  joins ADR 0007's inventory as a checked pair instead. The check reads the
  header through the `readNativeSource` entry point that
  `native_constants_test.go` already publishes. The comment now points at that
  check instead of standing in for it. This is a missed case of a convention
  that already runs, not a new one.

  One finding changed an assumption of this decision. The Go half is *not*
  behind a build tag, so it is linked and reflected over. Only the header is
  read as text. ADR 0007's inventory has the detail.

  **Amended.** A later change deleted the header. Native code never read the
  struct, so the Go struct is now its only declaration (ADR 0007).
- *Bridge* moves into `CONTEXT.md` and states this rule. The one-line
  definition under `AGENTS.md` Domain Concepts is removed, because each fact
  has one home.
- Deliberately out of scope: `overlayutil`'s callback registry is a
  per-component type over process-global state. `NewCallbackManager` is called
  twice in `factory_darwin.go`, while the ID pool, the free list and the
  generation counter are package vars. Three packages call `SetComponent` on a
  shared manager. That is internal to `overlayutil` and does not touch this
  boundary. It belongs with the architecture review's candidate 8, which
  already describes the same shape for `adapter/systray/adapter.go:14`.

  It should not be "fixed" until someone finds out whether one global ID space
  is deliberate. A design where any manager rejects a stale callback from any
  component is defensible.
- Also out of scope: the size of `overlay_darwin.m` and the eight `.m` files
  with no header. The first waits on ADR 0003's frame port. That port decides
  what crosses `overlay.h`, and it would redo any split done now. The second
  is file-layout drift, and drift is fixed with a guardrail, not a decision.
