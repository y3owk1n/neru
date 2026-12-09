# A shared derivation has one implementation

**Status**: accepted

In several places here the same arithmetic is written once per platform
backend, and nothing checks that the copies agree. There are two live
instances.

The subgrid breakpoints say where the nine cells of a 3×3 subgrid fall inside
one grid cell. They exist four times. The domain uses them to decide where the
cursor goes (`internal/domain/grid/manager.go`). Each overlay backend uses
them to decide where the cell is drawn
(`internal/adapter/overlay/render/grid/overlay_darwin.go`,
`internal/adapter/overlay/linux/overlay_shared_cgo.go`,
`internal/adapter/overlay/windows/overlay.go`). The 0.5 they round by is
declared five times. They agree today, but nothing makes them agree. A
disagreement means the cursor goes somewhere other than the cell a person
selected.

The font generic-alias parser existed three times and **did** diverge.
`sans_serif` resolved on macOS and Windows but fell through as a literal
family name on Linux. Whitespace was trimmed on Linux only. The Windows copy
had a `case "sans-serif"` that its own normalisation had already made
unreachable.

We wrote down the rule this repo had already followed twice without naming
it. **A value that more than one layer computes from the same inputs has
exactly one implementation, and it lives at the lowest layer that has more
than one caller.** *Shared derivation* is the word for such a value, and
`CONTEXT.md` defines it.

The part worth recording is the second half, *lowest layer with more than one
caller*. It does not say "the domain". Nothing outside the three platform font
resolvers cares what "sans" means. So the parser this ADR shipped with went to
`internal/adapter/platform/fontgeneric`, an untagged package among tagged
siblings. Each backend kept the one thing that is specific to it: which
concrete family its sans, serif and mono are.

Both precedents say the same. `internal/adapter/overlay/render/badge` is
untagged and tested. The Linux and Windows backends and both render style
packages import it. Badge sizing is not a domain concept. It is something
every renderer has to agree on. `internal/domain/grid/subgrid_keys.go` is in
the domain because the set a subgrid is drawn with and the set it is navigated
by have to be one set, and one of those callers is the domain. This ADR
created neither package. They are the precedent, not the exception.

## Considered options

- **Put every shared derivation in `internal/domain`.** The hexagon suggests
  this reading, and it is too strong. It would move fontconfig-flavoured alias
  vocabulary into the pure core, such as "sans", "monospace" and the
  fontconfig spelling of a font request. That code would serve three adapters
  and nothing else. The next contributor could fairly read it as permission
  for the domain to learn about GDI. A derivation belongs in the domain when
  the domain is one of the callers. That is why `SubgridKeys` is there and
  `fontgeneric` is not.
- **Leave the copies and check them with a cross-package test.** This is
  cheaper than any move, and it is the right answer in exactly one place
  (below). Rejected as the default. A test that asserts four implementations
  agree still leaves four implementations to maintain. It can only compare
  the cases somebody thought to write down. The font parser shows this. The
  three copies were close enough to look deliberate and different enough to
  be a bug.
- **Extract pure-but-private logic for testability alone.** The Windows
  software rasterizer is ~310 lines of alpha blending and SDF rounded-box
  maths in `internal/adapter/platform/windows/overlay.go`. It is pure Go and
  platform-free in everything but its build tag, and it stays where it is. It
  has one caller and no second implementation to disagree with.
  `.github/workflows/ci.yml` already runs `test` on all three operating
  systems, so it is testable today. Nobody has written the tests. Extracting
  it would add a package boundary and a test suite the maintainer cannot run
  locally, and that is how tests rot. This ADR is about divergence, not build
  tags.
- **Move the Objective-C copies into Go too, for completeness.** Rejected. The
  exclusion is deliberate and not pending. See below.

## Consequences

- **The rule stops at the language boundary.** Hint badge placement geometry
  is written in Objective-C (`hintRectForPlacement:` in
  `internal/adapter/platform/darwin/overlay_darwin.m`) and cannot call Go.
  When the second implementation is in another language, Go cannot be the one
  implementation. There the rule asks for a test that holds the copies
  together, not a deletion. Moving that geometry into Go would change what
  crosses the cgo boundary. That is the overlay-port work, and doing it under
  this rule would be that redesign without its design.

  The first such pin shipped with the placement vocabulary (#1289). The three
  values are declared once in Go.
  `internal/architecture/hint_placement_vocabulary_test.go` held that
  declaration, the macros in `internal/adapter/platform/darwin/overlay.h` and
  the `HintPlacement` enum to the same numbering. **Amended.** The enum now
  takes its values from the macros, so the native numbers cannot disagree. The
  pin checks only which macro `hintPlacementValue` returns for each Go
  placement. It checks *which placement each value means*, and not where the
  badge is then drawn. `hintRectForPlacement:` is still a single Objective-C
  implementation with no Go counterpart to disagree with.

  The badge metrics are copies in both languages. Padding, the auto corner
  radius caps and the hint arrow size are point values in `render/badge` that
  Linux and Windows scale. `internal/architecture/badge_metrics_test.go` holds
  them to the formulas in `overlay_darwin.m`.

  Two more pins followed, where the copy was a rule and not a constant. They
  covered the recursive-grid label-autohide rule (#1298) and the
  sub-key-preview autohide rule one level down (#1323). Each pin read the
  Objective-C guard into something it could run. It then compared that answer
  with the Go rule over the cases that separate them: the multiplier that
  disables autohide, the threshold itself, and each dimension one pixel under
  it. The second pin first had to read *both* copies out of their sources. The
  Go one was behind `//go:build linux && cgo`, and a test on the macOS host
  could not link it. #1297 gave the Go rule an untagged home. That needed the
  Windows drawing to converge first. Its predicate measured the whole cell
  instead of a sub-cell, because it drew a different thing.

  Both pins are gone again, for the reason this ADR prefers (#1691). The rule
  stopped needing a native copy. The copy existed because macOS draws its
  depth transition in Objective-C frames that never return to Go. So "does the
  label fit this interpolated cell" had to be decided there. Fitting the font
  to the cell made it a question a draw can answer before it starts. The
  answers are the size and visibility a transition holds and the ones it ends
  on (`recursivegrid.Style.FitTransition` and `FitDraw`). Both now cross the
  bridge as plain values in `GridCellStyle`. The two pins and the comparison
  vocabulary they shared were deleted with the copies.
- **Deletion cannot enforce this half of the rule, so the pinned copies are
  listed here.** Seven language-boundary copies were pinned as of
  #1407: the three named above, plus the synthetic key-up and modifier-toggle
  wire prefixes. `internal/adapter/platform/darwin/eventtap_darwin.m` and
  `internal/adapter/platform/linux/overlay_wayland.c` format them with
  `printf`, because neither can import `internal/domain/keyvocab`.
  `internal/architecture/keyvocab_wire_test.go` holds them to that package.
  That test predates this ADR, and the placement-vocabulary pin followed its
  example. **Amended (#1691):** that change deleted the two autohide pins with
  their copies, as above, so five copies are pinned now.

  The fifth is the first pin over a *list*. It covers the named keys, which
  are typed out twice in Objective-C. `gSpecialNameToCodeMap` in
  `keymap_darwin.m` turns a written binding into a keycode. `specialKeyName`
  in `eventtap_darwin.m` turns a keystroke back into a name. The two tables
  are not copies. The inbound one has the `Enter` and `Backspace` aliases and
  the outbound one must not. Otherwise one keystroke would reach the mode
  handler under two spellings. **Amended.** The first pin read both tables and
  the `KeyCode` enum as text. Two behaviour tests in
  `internal/adapter/platform/darwin/named_keys_integration_darwin_test.go`
  replace it. `TestParseKeyString_NamedKeys` parses every name in
  `internal/domain/keyvocab` and checks the Carbon key code it maps to.
  `TestSpecialKeyName_VocabularySpelling` checks the name the tap gives each
  of those key codes, and that no other key code gets one. F21 to F24 and
  `Insert` are the deliberate gaps, since Carbon declares no key code for
  them. The numpad folds from #1372 are on the keymap side only, and
  `keymap_integration_darwin_test.go` checks which key folds where.

  The sixth is a list again. It names each keysym the keypad reports.
  `neru_normalize_xkb_name`
  (`internal/adapter/platform/linux/wayland_keymap.c`) decides the names. Go
  has two copies of them: the keysym cascade in
  `internal/adapter/eventtap/linux/x11_cgo.go` (#1385) and `evdevKeyNames` in
  `internal/adapter/eventtap/linux/evdev_keys.go` (#1399). **Amended.** The
  first pin read the C source and both Go copies as text. Two behaviour tests
  replace it. `TestEvdevKeyName_KeypadWayland` and
  `TestX11KeyFromLookupKeypadNav` compare each Go copy with `xkbKeysymName`,
  which runs the C function itself, on every Linux run.

  The seventh was a *layout*. Go allocated `callbackContext`, declared in the
  darwin bridge's `callback_context.h`, on the C heap. Native code retained it
  across two `dispatch_async` hops. The `//export`ed Go side cast it straight
  to `overlayutil.CallbackContext`. **Amended.** Native code only passed the
  pointer back and never read a field, so nothing needed the C typedef.
  `overlayutil.CallbackIDToPointer` now allocates the Go struct's own size on
  the C heap and writes the Go struct into it. The same change deleted the
  header and its pin.

  That list was the complete set of *pinned* copies as of #1407. Of the five
  left after #1691, the placement-vocabulary and wire-prefix pins still read
  source as text. Behaviour tests now cover the two key-name lists, and the
  layout copy no longer exists.

  The list does not claim that no other copies exist. Sweeping for them while
  writing the sub-key preview pin found more. The nearest was ten lines below
  it in the same pair of methods. It decides which sub-cell of the preview
  mini-grid is left blank: the center one when both next-level dimensions are
  odd. `drawSubKeyPreviewInCellRect:` decides it, and so does Go. #1297
  changed how many copies there are, not whether they are pinned. The Go copy
  is now `blankSubKeyPreviewIndex`
  (`internal/adapter/overlay/render/recursivegrid/subkeypreview.go`). Linux
  and Windows both draw from it, so their drawing is not a third copy. It is
  still not pinned, and this list says so plainly.

  The same change, #1297, found a second unpinned difference in the same pair
  of methods and left it in place. When it gets fewer keys than sub-cells,
  `drawSubKeyPreviewInCellRect:` refuses the whole mini-grid, while
  `SubKeyPreviewCells` labels what it can. No configuration reaches it.
  `recursivegrid.Manager` refuses a key mapping of the wrong length and drops
  a per-depth override that does not match its depth's shape. Fixing either
  would be a behaviour change on a platform with no bug to fix, so it is
  written down here and not pinned.

  Everywhere else this ADR is enforced by there being nothing left to diverge
  from. Here it is enforced only by someone having written the pin. A copy
  that gains a pin adds itself to this list in the same change.
- **"Lowest layer with more than one caller" is a judgement someone has to
  make, and it changes.** A derivation with one caller is not shared and
  should stay private. The second caller is what triggers the move. The move
  is cheap because it is a pure function. The risk is a `common` package that
  collects everything a second caller ever touched. That is why `CONTEXT.md`
  lists *helper*, *util*, *common code* and *shared logic* as the words to
  avoid. A shared derivation is named for what it derives.
- **This ADR shipped one instance and left two known ones in place.** The font
  parser is collapsed here (#1286). The subgrid breakpoints and the 3×3 written
  five times were filed separately (#1287). They touch the drawing path on
  every backend and deserved their own diff. They were collapsed in #1292. There
  the mode layer and all three overlays started asking `internal/domain/grid`
  for the cells instead of dividing the rectangle themselves. Naming the rule
  before finishing the work is the point. The next platform backend should not
  have to infer it from two packages that never explained themselves.
- **A near-miss gets a second name, not one implementation.** #1299 finished
  the centering sweep #1288 started, and it came down to one pixel. Two forms
  of "put this rectangle on that point" were in use: `center ± half`, and the
  `center - half, + size` form the shared `badge.CenteredIn` already used.
  They always agree on the near edge. They agree on the far edge only when the
  dimension is even. Collapsing them would have moved the right edge of the
  monitor-select panel and of a hint badge by a pixel.

  Both are named now, `badge.CenteredOn` beside `badge.CenteredIn`, and each
  doc comment points at the other. The sites that place a static rectangle on
  a point call one of them on both Linux and Windows. Those are hint badges,
  the hint boundary highlight and the monitor-select panel. The animated
  indicators are left out on purpose, and each says so in its code. The
  virtual pointer floors its half at one pixel. The mouse-action indicator
  rounds a float diameter on Linux and places a native window on Windows. So
  neither is this derivation under a different spelling.

  This rule asks for one implementation per derivation. Two derivations that
  only look alike should be marked as different, because a later reader will
  try to "simplify" a near-miss.
