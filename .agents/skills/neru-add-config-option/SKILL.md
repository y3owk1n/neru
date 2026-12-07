---
name: neru-add-config-option
description: "Add or change a Neru config.toml option end to end: struct field, shared and platform defaults, validation, examples, docs, and hot-reload behavior. Use whenever a change adds, renames, or removes a key in the TOML config schema. Not for theme palette entries or CLI flags."
---

# Adding a config option to Neru

A config change fails review when one link of the chain is missing. Typical
gaps are a default that exists on macOS but not Linux, a validator that never
runs, or an example file that still shows the old key.
`internal/config/AGENTS.md` states the contract and which test fails for each
link. This skill gives the order.

Five steps apply to every option. Four more apply only sometimes. Those four
turn a one-line option into a ten-file change.

## The universal five

1. **Schema.** Add the struct field in `internal/config/config.go` with a
   `toml:"snake_case_name"` tag that matches the surrounding section. Follow
   the existing nesting. Options go in their feature's sub-struct, not at root.
   Then run `just genschema` to render the field into
   `schemas/config.schema.json` for editors.
   `TestConfigSchema_Generated` fails until you do.
2. **Shared default.** Set it in `newDefaultConfig()` in
   `internal/config/config_defaults.go`. Assign the field by name even when
   the value is the zero value, and add a comment saying what the zero means.
   An unwritten zero looks the same as a forgotten one.
   `TestSchemaFieldDefaults` fails on an omission.
3. **Example.** Add the line to `configs/default-config.toml`. This is the
   file a user copies. Comment the line out if the option has no default. An
   uncommented empty value claims a default that does not exist.
   `TestConfigExampleOptions` fails when the line is missing.
   Update the mode-specific examples (`grid-only-config.toml`,
   `hints-only-config.toml`, `recursive-grid-only-config.toml`) only if they
   show the affected section. They are partial on purpose, and
   `TestRender_ShippedExamples` checks only their *keys*. These four files
   are the full shipped set, and `configs/embed.go` lists them. Any other file
   in `configs/` is a working file, not a project artifact. Only
   `default-config.toml` is embedded. The tests read the rest from disk.
4. **Docs.** Add the row to `docs/reference/configuration.md`. It is the one
   home for config reference facts. Do not also describe the option in
   `docs/contributing/architecture.md` or README.
   **No test catches a missing row.** A reviewer has to check this link by eye.
5. **Platform column.** Add the option's path to `PlatformSupport()` in
   `internal/config/platform_support.go`. Say which of macOS, Linux and
   Windows the option does something on. Declare it even when the answer is
   all three, since an unwritten column looks the same as a forgotten one.
   `TestConfigOptionPlatforms` fails on an option with no declaration.
   A narrower column needs a note in words the user can read. The note shows
   up in the load-time warning, the `neru doctor` `platform_support` row and
   the published table. Regenerate the table with `just gensupportref`. A
   `config.Color` is declared at the field, not at its `light` and `dark`
   leaves (`docs/adr/0013-parity-is-measured-in-words-not-subsystems.md`).

Steps 2 and 3 exempt three shapes. An option with one of them passes both
tests even if you skip the work:

- the `light`/`dark` leaves under a `Color`
- a collection that ships empty
- any field of a repeated table that ships no entries (`app_configs`, `layers`)

Do the work anyway. See `internal/config/AGENTS.md`.

## The conditional four

Each one can be skipped. When it applies, it adds a file.

- **Platform override.** If a platform needs a different default, set it in
  `applyPlatformDefaults()` in the matching `config_<os>.go`
  (`config_darwin.go`, `config_linux.go`, `config_windows.go`,
  `config_other.go`). `DefaultConfig()` in `config_platform.go` applies both
  layers, so never call `newDefaultConfig()` directly from feature code.
  Nothing checks this, so cover the difference with a test.
- **Validator.** Add checks to the relevant `Validate*` method on `*Config` in
  `internal/config/validators_*.go` (hints, grid, style, hotkeys, macros,
  pointer, appconfig, …). An invalid value must fail validation with a clear
  message. Do not clamp it silently. New enum-like strings get an allowlist.
  A new `Validate*` method must be called from `ValidateWithWarnings` in
  `validate.go`, or `TestValidatorLadder` fails.
- **Derivation helper.** If the daemon uses a different value from the one
  the user writes, resolve it once after the config is assembled. Do not
  resolve it in each consumer. `internal/config/grid_labels.go` and
  `held_repeat.go` are the worked examples. The declared default stays what a
  user would type.
- **Cross-field rule.** If the option only makes sense with another one, and
  a user could fix the mismatch, add it to `Warnings`. It then travels on
  `LoadResult` and shows in `neru config validate`. A `logger.Warn` reaches
  no user (ADR 0002, `docs/adr/0002-severity-tiered-config-validation.md`).

## Hot reload

`internal/config/loader` handles hot reload (load/watch/persist/
set-field). If the option should be settable at runtime with `neru config set`,
check that the field path resolves through the loader's set-field lookup. If
the option needs a restart on purpose, say so in the docs.

## Tests

- Table-driven validator tests next to the validator you touched
  (`validators_*_test.go`). Cover the default, a valid custom value, and at
  least one rejected value.
- If the default differs per platform, test it in `config_defaults_test.go` or
  the platform-tagged config test.

## Verify

```bash
just test-foundation    # the fast cross-platform-safe slice
```

That recipe runs every package that holds this skill's guardrails: the config
package, its loader, and `internal/architecture`.

Then run the standard pre-commit gate from AGENTS.md.
