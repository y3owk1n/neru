# One grammar for mode commands

**Status**: accepted

A mode command (`hints --action left_click`) reaches the daemon from three
places: the CLI, a hotkey binding, and a direct IPC caller. Each one had its
own parser. `internal/cli/mode_commands.go` validated fully. The IPC
controller's mode-option parser validated partially and differently.
`internal/config/validators_hotkeys.go` stopped at the command word, so a
binding with a typo showed up only when the key was pressed.

The three had already drifted. `--on-exit requires --action` existed on the
CLI side only. Four error strings differed. Per-mode flag support existed only
in the CLI, so `grid --search` in a binding activated grid and silently
dropped the flag.

We decided that one package under internal/domain, `internal/domain/modecmd`,
holds the whole grammar. The CLI, the IPC controller and the config validator
all call it. The grammar covers the flag vocabulary, which modes accept which
flag, parsing, validation, and rendering back to arguments.

## Considered options

**A typed payload on the wire instead of an argument list.** This would remove
the CLI's render-then-reparse round trip. Rejected. `docs/reference/cli.md`
documents `{"action":"hints","args":[]}` and invites scripts to use it, so the
argument-list shape is public API. The hotkey path has to parse text anyway,
because a binding is a string in `configs/default-config.toml`. The parser
would stay either way, and only the CLI would benefit.

**Keep both validators and check them against each other with a test.** This
is cheaper, and it would catch future drift. Rejected because the drift has
already happened, and a test would have recorded it without preventing it.
The rules cut across several concerns (action vocabulary, flag
co-dependencies, per-mode acceptance). Two implementations that agree on all
of them only do so by constant upkeep.

**A data-only flag descriptor with parse and render as switches**, with
exhaustiveness checked by an `internal/architecture` test. This is the house
style, and this repo usually puts contracts in the guardrail suite. Rejected
for this one case. A switch with a `default:` clause is the shape that let the
per-mode divergence go unnoticed, and here the compiler can do the job. Each
flag descriptor has its own `Set` and `Render` closures. Adding a flag is one
table entry, and there is no branch to forget.

## Consequences

- A `domain` package knows CLI flag spellings. That looks backwards for a
  hexagonal core, and it is deliberate. The flag names are the vocabulary the
  user writes in `configs/default-config.toml`. They are not a detail of the
  delivery mechanism.
- The grammar cannot import `internal/config`, because config validates
  bindings and so must import the grammar. To make that possible, the
  strategy, label-direction and cursor-selection-mode constants move down out
  of `internal/config` and `internal/app/modes`.
- Error messages are context-free, since one string now serves a shell user,
  an IPC response and a config error. Advice that named `neru action X` on the
  CLI and `action X` on the wire is reworded to be true in both.
- `--debug` becomes its own IPC action instead of a mode flag. It never
  activated anything. It went straight to a probe and returned a summary
  string. Leaving it on the Activation would bring back a field that means
  nothing to the handler.
- The mode handler takes an Activation directly. Its three activation entry
  points become one, and the field-by-field copying between two option
  structs is deleted. `OnExit` keeps its nil-versus-empty contract (nil keeps
  the prior steps, empty clears them), and the round-trip test checks it.
