# Parity is measured in words, not subsystems

**Status**: accepted

Linux is labelled beta, "good for daily driving", with what is missing sitting
"around the edges rather than in your way." The list of those edges is
[Known Gaps](../reference/platform-support.md#known-gaps). The roadmap sends
every contributor to it instead of keeping a second copy, "so the status you
read is the status the code reports."

A sweep of the tree against that list found it was neither correct nor
complete. Two of its seven entries are not gaps. Secure input detection is a
macOS concept with no X11 or Wayland counterpart. GNOME Wayland is a
supported-desktop decision, not a missing capability.

Eight real divergences were missing from it. Among them:

- `neru services` installs a launchd plist on macOS. On Linux it returns
  `CodeNotSupported` from every subcommand, for lack of a systemd unit.
- `neru docs` is `CodeNotSupported` on Linux, while `systray/open_other.go` in
  the same repo already shells out to `xdg-open`.
- `ShowNotification` has an empty Linux body, while its sibling `ShowAlert` at
  least refuses out loud.

The drift has one cause, and it is not neglect. The list was kept at the level
of the capability matrix, and the matrix asks the wrong question. It asks
whether a subsystem works.

`smooth_scroll` is a cross-platform block in the config schema that only
`platform/darwin/scroll_animator.go` ever reads. On Linux it is parsed,
validated, and silently ignored. Meanwhile the matrix reports scroll injection
✅ on all three backends, because scroll injection does work. Hints are ✅
while `DrawHintSearchInput` in the Linux overlay manager refuses
unconditionally on every backend. A subsystem can be green in every cell while
a word a person wrote in their config file means nothing.

So we decided on the unit of measurement instead of the backlog. **Parity is a
promise about every name a person can write.** That means every Option, mode
flag, action and command. It is a *behavioral* promise on one named Linux
stack, **wlroots Wayland with a CGO build**.

That stack is a protocol family (layer shell, `zwlr_virtual_pointer` and
evdev), not one compositor. Sway, Hyprland, niri, River and Wayfire are all in
it, and sway is what CI runs. An upstream defect in a single compositor is a
documented exception, not a parity failure. niri is the live example. Its
tiled windows expose no on-screen position (niri#2381), so hints misalign
there, and no work in this repository can change that.

The other supported backends owe the same capabilities and have their own
documented limits. Three capabilities are exempt because the concept exists
only on macOS, and the list is closed: secure input detection, screen-sharing
hide, and system cursor hide. Anything not on that list is a gap, whatever the
matrix currently claims.

This is the `Vocabulary` entry in `CONTEXT.md` applied to platforms. A
vocabulary is "a closed set of names a person can write and Neru promises to
recognise". A name that is recognised on one platform and inert on another
breaks that promise. The matrix has no way to see it.

## Considered options

- **Matrix equality: every Linux cell matches macOS.** Cheap to state and
  cheap to check, and it is what the repo has been doing. It is how
  `smooth_scroll` got into the config schema, the documentation and the
  validators without anyone noticing that no Linux code path reads it. A
  measure that cannot detect its own most recent failure is not a measure.
- **Behavioral equivalence on all three backends.** This is the honest reading
  of "make Linux match macOS", and it cannot be achieved. X11 cannot do
  modifier passthrough at all. `XGrabKeyboard` is all-or-nothing, and
  `XSendEvent` is ignored by most applications. Adopting this definition would
  mean either never reaching parity, or deleting a working Wayland feature to
  level down.
- **Blessing X11 instead of wlroots.** X11 is more widely deployed. It has
  proper global hotkeys through `XGrabKey` instead of a passive evdev read, and
  it needs no `input`-group membership. AT-SPI reports screen coordinates
  there, so it avoids the window-origin problem that Wayland clients cannot
  solve for themselves.

  It was rejected for its ceiling. It has two gaps: modifier passthrough, and
  an unmodified scroll that carries whatever modifiers the X server records
  the user as physically holding. Both are properties of the display server,
  and the first cannot be fixed at any budget. Blessing the stack whose gaps
  cannot close makes the goal unreachable by design. The gaps left on wlroots
  are operational: an `input`-group setup step, and window origins resolved
  through compositor IPC.
- **Keep the matrix as the definition and add a second list for words.** That
  gives two lists, one a superset of the other, and no rule for which wins.
  `docs/reference/platform-support.md` already owns capability status. The fix
  is to make its gap list answer the vocabulary question, not to add a rival
  list.

## Consequences

- **Platform support per word is declared once and guardrailed.** It lives
  beside the config schema and the modecmd descriptor table, the two places
  that already own the words. The load-time warning, `neru doctor` and the
  documentation rows are generated from it. ADR 0006 decided the same for
  Options, and ADR 0008 for vocabularies generally.

  The guardrail is the ADR 0011 case. An option that is neither shared nor
  declared compiles, lints, passes every test, and ships as a silent no-op.
  That is how `smooth_scroll` got in.

  The declaration has a **platform column, not a darwin-only flag**. So
  Windows rows exist from the first commit, even though no Windows work is
  scheduled here. Windows has ten known gaps of its own and the same problem.
  Changing a boolean into a column later would mean touching every call site.
- **A darwin-only option warns and never errors.** ADR 0008 keeps `Insert` and
  `F21` to `F24` in the shared key vocabulary, although macOS has no Carbon
  keycode for them, so that one config file works on every platform. Refusing
  to start on an option that is inert here would swap a silent lie for a
  portability break. The daemon says so once at load, `neru doctor` shows a
  row, and it runs.
- **Two "exclusives" were not exclusive.** Smooth scroll is documented as
  needing "a synthesizable continuous scroll event stream". But uinput has
  `REL_WHEEL_HI_RES`, `wl_pointer` axis values are continuous, and libei
  sends scroll deltas. So it moves to the gap list, pending a spike that could
  still kill it. *(Amended: the spike ran and smooth scroll ships. This
  paragraph's claim that all three injection paths have the primitive was two
  thirds right. See the amendment at the end.)*

  The Vision (OCR) hint strategy is macOS-only for lack of an engine, not for
  lack of an API. Linux arguably needs it more than macOS does, because AT-SPI
  coverage depends on the toolkit in a way the AX tree does not. It moves to
  the gap list too.

  System cursor hide stays exempt, but its stated reason was wrong. `xfixes`
  is already linked in `platform/linux/cgo.go`, so X11 could do it. Wayland
  cannot, because a client may not hide another client's cursor, and the
  blessed stack is Wayland.
- **The OCR engine is linked, like every other native dependency.** Released
  Linux binaries are already built `CGO_ENABLED=1` and dynamically linked.
  Step 1 of `LINUX_SETUP.md` already makes twelve shared libraries a required
  install. So `#cgo pkg-config: tesseract lept` adds one line to an existing
  list, not a new kind of obligation.

  In return it gets the idiom the whole Linux tree uses, the `_cgo`/`_nocgo`
  twin for free, in-process operation, and a C API that returns word-level
  bounding boxes directly instead of output to parse. The alternatives were a
  `PATH`-discovered binary and `dlopen`. The first breaks the idiom for one
  feature. The second invents a symbol-binding pattern nothing else in the
  tree uses, and turns ABI drift into a runtime hazard.
- **That does not make a missing engine an acceptable startup failure.**
  Tesseract is the first library on that list that is required for a
  *non-default* strategy. `hints.strategy` defaults to `axtree`, so most
  installs will never use it. Under dynamic linking, a missing
  `libtesseract.so` stops the daemon before any Neru code runs. That is ADR
  0012's criterion. So the install documentation names it as required, not
  optional, and the packaging lists include it.
- **Runtime resolution is needed whatever the linking choice.** An OCR engine
  needs language data at use time. That is `tessdata`, found through
  `TESSDATA_PREFIX` and shipped as its own distribution package. No linking
  strategy solves that. So the "fails loudly when it cannot resolve" behavior
  exists anyway, in the one place it must: a `Health` check that reports
  `CodeNotSupported` naming the missing language data.
- **The `vision` strategy is not one capability, and only part of it ports.**
  `VisionPort.DetectElements` runs three macOS requests: text recognition,
  rectangle detection and saliency. `config.HintsVisionConfig` exposes the
  second as `detect_rectangles` plus four `rectangle_*` tuning options. An OCR
  engine covers the text half only. So those five options are **declared
  darwin-only now**, instead of being left undefined until an OCR engine is
  added.

  The alternative was contour-based rectangle detection. That means a heavy
  new required library for a sub-feature of a strategy that is not the
  default, which fails the "every option is a cost" rule twice. Linux `vision`
  is text-only and says so. *(Amended: the contour detector later shipped in
  pure Go and now covers the rectangle half on Linux and Windows. See the
  amendment at the end.)* Deferring the decision was the worst of the three
  options, because it leaves five options in the undefined state this ADR
  exists to end.
- **OCR needs a screen-capture backend that does not exist.** There is no
  capture code anywhere in the tree. There is no screencopy, no PipeWire and
  no `XGetImage`, and `adapter/vision/adapter_other.go` stubs `CaptureScreen`
  alongside `DetectElements`. So capture is a prerequisite in its own right.

  It is done per backend (`wlr-screencopy` on wlroots, `XGetImage` on X11, the
  portal only for KDE), not through xdg-desktop-portal ScreenCast everywhere.
  A consent picker in front of a hint refresh would be a latency and
  consent-fatigue regression, and the blessed stack does not need to pay it.
- **The non-blessed backends get bounded fixes, not behavioral parity.** X11's
  unmodified-scroll leak has a real symptom. Binding `Ctrl+J` to a plain
  `scroll_down` sends ctrl+scroll for as long as ctrl is held, and most
  applications read that as zoom. It also has a known fix, which is reading
  live key state through `XQueryKeymap` in the C bridge. It gets fixed. X11
  modifier passthrough is documented as inherent to the display server, and
  closed.
- **Linux behavior becomes observable.** The definition is behavioral, and the
  project is developed on macOS, where nothing can run it. CI runs `just
  test-ci` on `ubuntu-latest` with no display server, so every Linux test that
  would touch one skips. `test-desktop` runs on no platform at all.

  A headless sway job is what makes any claim in this ADR checkable. A
  throwaway runner is the one place the desktop-driving tier is safe to run.
  It is opt-in locally because it takes over the machine.
- **Four things are outside the boundary, and say so.**
  - GNOME/Mutter Wayland and Cosmic are supported-desktop questions, not
    parity gaps.
  - The `CGO_ENABLED=0` Linux build is a near-total stub, with full
    `CodeNotSupported` mirrors across cursor, click, scroll, hotkeys, overlay,
    screens and focus. macOS does not offer that configuration at all. It is a
    distribution convenience, and it says so at startup instead of failing
    feature by feature.
  - Service management covers systemd user units. Other init systems report
    `CodeNotSupported`.
- **A feature is not complete until its platform support is decided.** Closing
  fourteen gaps changes nothing if the fifteenth is created next month.
  Nothing that existed before this ADR would have stopped it. `smooth_scroll`
  reached the schema, the validators and the documentation without a Linux
  code path, and broke no rule.

  macOS may still ship first. It is the reference implementation and the
  platform the maintainer runs. What changes is that a feature added on macOS
  alone is *incomplete* until Linux has it or it is declared. That decision is
  made at merge, as a Known Gaps entry, not found by an audit two years later.

  For config options this is enforced, not just promised, because the
  guardrail above already fails the build. The policy covers what the
  guardrail cannot see: commands, actions, and behavior.
- **Linux graduates on a stated criterion.** `CROSS_PLATFORM.md` defines
  **Stable** as "fully featured, a gap on this platform is a bug". That is
  nearly a restatement of parity, and nothing said when the label flips. It
  flips when the Linux entries in Known Gaps are empty for the blessed stack,
  and the sway CI job is green and required for merge.

  A label with no criterion either never moves or moves on a feeling. Fourteen
  tickets with no defined end state is how "beta" becomes permanent.
  *(Amended: both halves came true and the label did not flip. This criterion
  gated Stable on parity while noting in the same sentence that Stable was
  parity restated. See the second amendment at the end.)*
- **Two new words in `CONTEXT.md`.** The words are *Parity* and *Blessed
  stack*. The first is needed because the word is the decision, and it was
  used loosely enough before to mean either measure. The second is needed
  because without it, *Parity* has to explain which Linux it means every time
  it is used.

## Amendment: X11 has no sub-notch scroll

The smooth-scroll spike this ADR called for has run, and one sentence above
needs correcting. "uinput has `REL_WHEEL_HI_RES`, `wl_pointer` axis values are
continuous, and libei carries scroll deltas" was offered as evidence that all
three Linux injection paths have the primitive. Two of them do. **X11 does
not**, and no budget changes that.

Core X11 scrolling is buttons 4 to 7, and a button event is one notch by
definition. The XI2 protocol specification says so directly: "One unit of
scrolling in either direction is considered to be equivalent to one button
event".

Real devices scroll smoothly through an XI2 scroll valuator. The XTEST pointer
that `XTestFakeButtonEvent` drives has none. The X server allocates it through
`CorePointerProc` (`dix/devices.c`) with exactly two axes, `Rel X` and
`Rel Y`. No XI2 request lets a client add a scroll class to a device. Only an
input driver can, at device init.

So on X11 there is no sub-notch value to send. Like modifier passthrough, this
is a property of the display server, not unbuilt work.

That does not make smooth scroll an exclusive again, and the option is not
declared inert on Linux. People write `smooth_scroll` to get a scroll that
arrives as a movement instead of a jump. X11 delivers that from two notches
up. The animator spreads the same eased curve over whole notches. It honours
`steps`, `max_duration` and `duration_per_pixel` exactly as the other backends
do, and travels exactly as far.

The size where it does not work is the common one, so here are the details. A
scroll worth one notch has one event to send, however it is scheduled. The
default `scroll_step` of 50 pixels is exactly one notch. So a plain
`scroll_down` on X11 is not animated. It goes out immediately and unchanged,
instead of being held back for a curve it cannot express.

Turning the option on there gains nothing for that binding, and costs nothing
either. `scroll_step_half` and `scroll_step_full` do animate. This ADR already
has a slot for this kind of limit: "the other supported backends owe the same
capabilities and carry their own documented limits". The limit is documented
as footnote ⁴ of the Capability Matrix, stated as the scroll size a person
will notice, not as a protocol fact.

Two more findings from the spike. They are recorded because otherwise the
next person loses the same day:

- **On wlroots the fraction goes through the virtual pointer, not uinput.**
  `zwlr_virtual_pointer_v1.axis` leaves the discrete step count at zero.
  wlroots forwards a zero step count to the focused client as a plain
  continuous `wl_pointer.axis`, with no accumulator in front of it. The uinput
  `REL_WHEEL_HI_RES` route arrives as `axis_value120` instead. A client older
  than `wl_pointer` version 8 accumulates that to whole notches before it sees
  anything.

  The animator uses the virtual pointer for that reason. It is also the path
  the headless-sway job can observe. That job runs `WLR_BACKENDS=headless`
  with no libinput, so nothing written to a uinput device reaches the
  compositor there at all.
- **The claim is measured on wlroots only, and on one path of it.**
  `TestScrollAtCursor_SmoothSubNotch` maps a real xdg-shell window under
  headless sway. It asserts that a sub-notch delta arrives with no notch count
  attached and with axis source `continuous`.

  Three things are *not* measured, and say so wherever they are stated: the
  X11 conclusion, the KWin one (read from libei's `ei_device_scroll_delta`
  contract), and the uinput `REL_WHEEL_HI_RES` route, which that job cannot
  observe at all. An Xvfb harness would let the X11 half be checked instead
  of argued.

## Amendment: Stable was parity restated, so it could not gate on parity

The graduation criterion this ADR set has been met, and it is not being
followed as written. Both halves came true. The Linux entries in Known Gaps
are empty for the blessed stack, and the headless-sway job blocks merges. Yet
Linux stays Beta. That is a change to this ADR, not a lapse from it, and the
reason is in the consequence itself.

"Linux graduates on a stated criterion" noted that `CROSS_PLATFORM.md`
defined **Stable** as "fully featured, a gap on this platform is a bug". It
called that "nearly a restatement of parity", and then used that definition
as the trigger anyway. So the label was always going to flip as soon as
parity closed. It would not flip because Linux had been shown to be reliable.
It would flip because Stable had never been defined as reliable.

The criterion measured coverage twice and exposure never. Parity closing is
what made that visible. Nothing about the fourteen tickets went wrong.

So the two claims separate. **Parity** is a claim about coverage. Every name a
person can write means here what it means on macOS. That can be proven
against a checklist, and it is now true.

**Stable** is a claim about reliability, and no checklist establishes it.
Fourteen capabilities were added in a fortnight on a platform the maintainer
does not use daily. Each was proven by a CI job, not by use. A CI job cannot
tell us how they behave on a real compositor under a real workload over
weeks. `CROSS_PLATFORM.md` now defines Stable as "fully featured *and* proven
in use". It should have had that definition before it was used as a gate.

The discipline this ADR insisted on stays, because it has to. "A label with no
criterion either never moves or moves on a feeling" is the failure a nervous
maintainer reaches for when the checklist runs out. Replacing a criterion that
fired with a judgment call would defeat this ADR on its last page.

The replacement is falsifiable. Linux moves to Stable after six consecutive
releases in which no Linux-only bug is filed.

- It counts releases, not calendar time, so a pause in shipping pauses the
  clock. Exposure is what is being measured, and an unreleased month provides
  none.
- It counts bugs *filed* in the window, not bugs still open at the end of it,
  because a bug found and fixed still happened.

The query that finds them is in `CROSS_PLATFORM.md`. So are the two things it
leaves for a person to decide.

Falsifiable is not the same as mechanical. This is stated so the next reader
does not mistake one for the other. Whether a single bug is Linux-only is a
judgment, and no label changes that. What this criterion removes is the
judgment that undermined the old one: whether the platform *feels* ready. A
maintainer can be wrong about six releases and a countable set of bugs, but
cannot put off the answer forever.

Two limits, recorded openly:

- **It can graduate on silence.** If few people run Neru on Linux, no bugs are
  filed. The criterion then passes for lack of users, not lack of defects.
  This cannot be fixed, because user counts are not observable from here. The
  alternative is a gate on adoption we cannot measure, and that is worse than
  a gate that can be passed quietly. A platform that generates no reports is
  at least generating no harm.
- **Performance is not in the criterion, because nothing measures it.**
  "Latency is the product", and the only benchmarks in the tree run through
  the platform-neutral simulation harness in
  `internal/app/simulation_benchmark_test.go`. There is no Linux latency
  measurement to gate on. A performance bar with no benchmark behind it is the
  same judgment call under a different name. Gating on it means building the
  measurement first.

## Amendment: Rectangle detection ported after all

This ADR declared `detect_rectangles` and the four `rectangle_*` options
macOS-only, because contour-based rectangle detection meant a heavy new
required library. The `contour` strategy later shipped as a pure-Go port of
wl-kbptr's detector, with no new dependency and no cgo. That removed the cost
the decision was based on, so the five options are now declared on every
platform. On Linux and Windows the `vision` strategy runs the contour detector
over the same frame its OCR reads, at the same time.

The two halves differ from macOS in four recorded ways:

- The detector scores nothing, so every rectangle scores one, and the
  confidence options never filter a rectangle.
- `rectangle_max_candidates` keeps the largest rectangles, since there is no
  score to rank by.
- The rectangle half uses the detector's shipped thresholds. `[hints.contour]`
  tunes the `contour` strategy only.
- A rectangle that a recognized word overlaps by at least
  `merge_iou_threshold` is dropped, so the word keeps its hint and the label
  hint search matches. Rectangles add hints where OCR found no text, such as
  icon buttons.

## Amendment: tesseract is loaded at first use

This ADR linked tesseract like every other native library and named it a
required install, because a missing `libtesseract.so` stopped the daemon
before any Neru code ran. It rejected `dlopen` as a binding pattern nothing
else used, and one that finds a changed ABI only at run time.

`ocr.c` now loads tesseract with `dlopen` at first use. A missing library is a
`CodeNotSupported` from text recognition, and the daemon starts. The trade
changed for three reasons:

- The required library cost more than this ADR counted. Tesseract and its
  dependencies are 30 packages and 52 MB on Ubuntu, for a strategy most
  installs never turn on, and grid modes need none of it.
- The function pointers take their types from `<tesseract/capi.h>` at build
  time, so the compiler checks every call as it did when linked. The ABI risk
  left is the one dynamic linking already had.
- Loading by name lets the binary find Fedora's `libtesseract.so.5.5`, which
  the linked binary could not, so the compatibility link the install guide
  asked for is gone.

The binding pattern is still new to the Linux tree. It stays in the one C
file that needs it.

## Amendment: text is read with yomi

ADR 0016 replaced Vision, tesseract and Windows.Media.Ocr with yomi, compiled
in on every platform. The tesseract amendment above no longer applies. The contour
detector now covers the rectangle half on macOS too.
