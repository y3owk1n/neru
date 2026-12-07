# Neru

Neru is a keyboard-driven, mouse-free navigation tool that makes every pointer
action reachable from the keyboard, instantly. This file is the glossary of
the words this repo uses for its concepts, and the words it avoids.

Mode, Port / Adapter and Semantic role are defined in `AGENTS.md`
under Domain Concepts and are not repeated here.

## Language

### Triggering work from the keyboard

**Hotkey**:
A key combination the daemon registers globally. Pressing it reaches Neru
before the focused application sees it.
_Avoid_: shortcut, accelerator

**Binding**:
The mapping from one hotkey to the ordered steps it runs.
_Avoid_: keybinding, mapping

**Step**:
One unit of work written in a binding: a mode command, an action, a shell
command, or a nested sequence.
_Avoid_: action string, command, entry

**Sequence**:
An ordered list of steps run as one unit. A binding, a macro body, a mode's
`--on-exit` and a hook are all sequences, and they all behave the same way.
_Avoid_: chain, pipeline, script

**Macro**:
A named, parameterised sequence that steps can invoke by name.
_Avoid_: alias, function, snippet

**Event**:
Something that happened inside the daemon, such as a mode opening or closing,
the focused app changing, a pause, or a sticky modifier armed. Each is one name
from `internal/domain/event`. It is published on the bus with its names, IDs,
coordinates and enums. It never includes UI text.
_Avoid_: notification, signal, callback

**Hook**:
The sequence a person writes under `[hooks]` for one event. It runs each time
that event fires. An event raised by a hook's own steps does not start that
hook again.
_Avoid_: listener, handler, trigger

**Focused app**:
The application the operating system currently sends keystrokes to. Neru
names it by the platform's application identifier. It uses it to decide which
per-app overrides apply.
_Avoid_: frontmost app, active app, current app, bundle ID as a bare noun

**Keymap**:
The [[Binding]]s in force right now. These are the current mode's bindings, or
the global ones when no mode is active, with the [[Focused app]]'s overrides
already applied. A keymap is built when the mode, the focused app or the
configuration changes. A keystroke looks up the current keymap and does not
build one. The decision is ADR 0005.
_Avoid_: dispatch table, hotkey map, resolved config, keymap table

### Configuring Neru

**Option**:
One setting a person can write in `config.toml`: one key path, one default,
one meaning. An Option is declared once. Its default, its line in the example
configuration and its row in the reference all derive from that declaration.
When they disagree, the declaration is right and the others are stale.
_Avoid_: setting, key, field, knob, param, config value

### Entering a mode

**Mode command**:
A step that names a navigation mode, written with flags, such as `hints --action
left_click`. This is the text form that a person writes in a binding or types
after `neru`.
_Avoid_: mode invocation, mode action string, launcher

**Mode flag**:
One named option a mode command accepts. The flag's definition lists the modes
that accept it.
_Avoid_: option, param, arg, switch

**Activation**:
The typed intent to enter a mode: which mode, plus the value of each mode flag
that was given. A mode command parses into an Activation. The CLI builds one
directly from its flags. Both reach the mode handler as the same value.
_Avoid_: mode activation options, request, params, opts, config

**Probe**:
A read-only query reporting what a mode would target, without entering it.
_Avoid_: debug mode, dry run, preview

### Drawing on screen

**Overlay**:
The transparent, always-on-top surface Neru draws on.
_Avoid_: window, HUD, canvas

**Frame**:
The complete description of what should be on screen for one mode. A mode
passes a Frame to the adapter. The adapter shows the overlay, switches to the mode and draws
it. The mode does none of that.
_Avoid_: draw call, render pass, overlay state

**Refresh**:
A mode putting its [[Frame]] back on screen after something changed under it.
There are three causes: a screen change, a theme change, and a monitor move.
Anything other than a mode restoring its own drawing is not a refresh, even if
a function has that name today.
_Avoid_: overlay resize, style re-resolution, hotkey re-registration, xkb state
reload, virtual-pointer repositioning

**Indicator**:
A small overlay that follows the cursor and shows state, separate from the
active mode's drawing. Examples are the mode indicator, the sticky-modifiers
indicator and the virtual pointer.
_Avoid_: badge, HUD, widget

**Badge**:
The chip drawn behind a label, such as a hint's, a recursive-grid cell's or a
monitor-select target's. It is a low-level drawing element, not an
[[Indicator]].
_Avoid_: pill, chip, tag

**Style**:
An overlay's resolved appearance: configuration combined with the current
light/dark theme. It is resolved once, at the adapter boundary.
_Avoid_: theme, palette, config

### Reaching the operating system

**Modifier**:
A key Neru presents as held while an action fires. A person names one on the
action itself, as in `--modifier ctrl`, or by turning on a sticky modifier
first. The action's definition says which of those two it accepts. The word
does not cover how a platform produces the effect.
_Avoid_: modifier flag, mod key, held key, chord

**Bridge**:
A package that compiles native source (Objective-C on macOS, C on Linux) and
exposes it as headers. A Bridge's interface is those headers, not its Go API.
Other packages call it by including a header. The Go import links the
compiled objects into the binary. So a package that includes a Bridge's header
also imports it directly, even when it calls no Go symbol there. That import
is deliberate. Untagged code cannot import a Bridge at all. It goes through a
build-tagged pair. The decision is ADR 0009.
_Avoid_: cgo package, native layer, FFI layer, glue

### Behaving the same on every platform

**Parity**:
The promise that Linux behaves as macOS does for every name a person can
write (options, mode flags, actions and commands) on the [[Blessed stack]].
Parity is defined over the vocabulary, not over subsystems. If a
capability is reported as supported while an [[Option]] it backs is silently
ignored, that is not parity. A closed, declared set of capabilities is exempt
because the concept is macOS-only. Anything not on that list is a gap, whatever
the capability matrix says. The decision is ADR 0013.
_Avoid_: feature parity, full support, cross-platform

**Blessed stack**:
The one Linux configuration where [[Parity]] is a claim about behavior. On
other stacks it is a claim about capabilities. The stack is wlroots Wayland
with a CGO build. It names a protocol family, not a compositor. So a defect in
one compositor is documented as an exception and does not count as a parity
failure. The other supported backends must provide the same capabilities, each
with its own documented limits. "Blessed" says nothing about popularity. It is
the stack whose remaining gaps can be closed.
_Avoid_: reference platform, primary backend, tier one

### Computing the same thing twice

**Shared derivation**:
A value that more than one layer computes from the same inputs, and must
compute the same way. Examples are where a grid cell is drawn, where the cursor
goes inside it, and what a written font name means. A shared derivation has
exactly one implementation. It lives at the lowest layer that has more than
one caller, which is not always the domain. When the second copy is in
Objective-C, Go cannot hold the only implementation, so a test keeps the copies
in sync. ADR 0007 has the reasoning.
_Avoid_: helper, util, common code, shared logic

### Stating a rule and keeping it true

**Contract**:
A binding rule stated in an `AGENTS.md`: something the code must do or must
not do. The guide files also hold guidance, rationale and product direction,
and those are not contracts. Only a contract can be *broken*, and only a
contract can get a [[Guardrail]]. A sentence claiming a guardrail exists must
name it.
_Avoid_: rule, convention, invariant, guideline, policy

**Guardrail**:
A test in `internal/architecture` that fails when a [[Contract]] is broken. A
contract gets one when breaking it is *silent*. The code compiles, the linter
passes, all other tests pass, and the breach ships anyway. A guardrail states
the rule in its failure message and cites the document that states it. The
document does not cite the guardrail back. When the type system can enforce
the rule, that is better than a guardrail, because it removes the contract.
The reasoning is ADR 0011.
_Avoid_: architecture test, lint rule, invariant test, check, assertion

### Naming what a person can write

**Vocabulary**:
A closed set of names a person can write and Neru promises to recognise, such
as the semantic roles, the named keys and the hint placements. A vocabulary is
declared exactly once, in Go. A validator, a platform table or a docs row is
derived from that declaration. A copy in another language is checked against
it by a test, the same way as a [[Shared derivation]]'s copy across a language
boundary. It is never generated. ADR 0008 decides which declaration a
contested vocabulary belongs to.
_Avoid_: role list, key table, lookup table, enum
