# Config — the option chain

`~/.config/neru/config.toml`, hot-reloadable via `loader/` (load/watch/persist/set-field).

Adding or changing an option touches **five links every time, and up to four more when the option needs them**.

The universal five all come from one declaration. **Three** of them have guardrail tests that fail when you skip them: the default, the example and the platform column. That is five tests, four in `internal/architecture` and one in `internal/configschema`. Link 1 is the declaration the other four are checked against. Link 4 has no test.

The conditional four are real code you would write either way. So generating the chain would save less than the file count suggests (`docs/adr/0006-config-options-get-guardrails-not-generation.md`).

## Universal — every option

1. **Struct field** in `config.go` (`toml:"snake_case"`, nested in its feature's sub-struct). The rest of the chain is checked against it. It also renders into `schemas/config.schema.json`, the schema editors read. Run `just genschema` or `TestConfigSchema_Generated` fails.
2. **Shared default** in `newDefaultConfig()` (`config_defaults.go`). Assign every field by name, even when the value is the zero value. An unwritten zero cannot be told apart from a forgotten one. Miss it and `TestSchemaFieldDefaults` fails.
3. **Example line** in `configs/default-config.toml`, commented out when the option has no default. Miss it and `TestConfigExampleOptions` fails. Misspell a key in any of the four shipped examples and `TestRender_ShippedExamples` fails, since the published schema refuses unknown keys. The decoder silently drops an unknown key, so a typo there is a dead line that looks like it works.
4. **Reference row** in `docs/reference/configuration.md`, the single home for config reference facts. **No test enforces this one.** Matching a Go field to a prose row is the fuzziest of the five, and ADR 0006 declined to check it. You and the reviewer must catch it.
5. **Platform column** in `PlatformSupport()` (`platform_support.go`). It lists the platforms where writing the option does anything, even when the answer is all three. Miss it and `TestConfigOptionPlatforms` fails. Name an option that no longer exists and `TestPlatformSupportNamesExist` fails. An option that is inert on a platform warns once at load and is never refused. `just gensupportref` generates the published table in `docs/reference/platform-support.md` from this declaration. The reference row says what the option does, and the column says where (ADR 0013). Actions (`internal/domain/action`) and mode flags (`internal/domain/modecmd`) have the same declaration.

## Conditional — only when the option needs it

- **Platform override** in `applyPlatformDefaults()` in `config_<os>.go`. Both layers are reached only through `DefaultConfig()` (`config_platform.go`), never `newDefaultConfig()` directly. No guardrail sees a per-platform difference, so cover it with a hand-written test.
- **Validator**, in the matching `validators_*.go` `Validate*` method on `*Config`. Reject invalid values loudly. Never silently clamp.
  - Range checks need not guard against NaN or infinity. `ValidateFinite` runs first in the ladder and walks the whole schema, rejecting any non-finite float. A new float option is covered with no per-field check (`TestConfig_ValidateFinite`).
  - An option need not have a validator. But a validator that exists and is not called by `ValidateWithWarnings` fails `TestValidatorLadder`, because it would never run.
  - A validator can go anywhere in the ladder except the end. The steps that go through `eachBindingAction` (`ValidateMacros`, `ValidateModeCommands`) close it. They read the bindings of the whole file, not one section, so they run after the validators that own those tables. Add a step below them and `TestBindingWalksEndLadder` fails.
- **Derivation helper**, when the value the daemon runs on differs from the value the user writes (`grid_labels.go`, `grid_sublayer_keys.go`, `held_repeat.go`, `ResolveThemeDefaults()` in `theme_palette.go`). It runs once the full configuration is assembled (file, override file and platform layer). That way the declared default stays the value a user would type, not the resolved one.
  - If it *writes* to the Config (`ResolveGridLabels`, `ResolveSublayerKeys`, `ResolveThemeDefaults`) instead of computing on read (`held_repeat.go`), **add it to `Config.ResolveDerived`** (`derived.go`). That is the one list of writing derivations, and it keeps `DefaultConfig()` and a load agreeing on what derivation means. A writer left out of the list runs at load and never again. Miss it and `TestDerivationChain` fails.
  - `loader.ResolveDerived` wraps it with one step that belongs to the loader (pruning launchers for disabled modes). That step cannot live here, because `config` sits below `loader`.
  - Writing is one-way. The loader keeps the configuration from before derivation on `LoadResult.Written`, and `neru config set` applies its change to *that* and derives again.
- **Cross-field rule**, when two settings only make sense together. If a user could act on it, it goes out on `LoadResult.Warnings` and reaches `neru config validate`. `logger.Warn` reaches no user (ADR 0002).

`held_repeat.accel_*` needed all four conditional links. That is how one option came to touch nine files, or ten now that the platform column is a separate link.

Link 5 has no exemptions, and it collapses one shape. A `Color` is declared at the field, not at its `light` and `dark` leaves, because a Color is one option to whoever writes it. The column is per OS and has no backend axis, on purpose.

The one limit finer than a column, passthrough on X11, is declared beside it as `X11InertWords`. The roots that detect the backend inject it into the loader (`loader.Service.WithBackendInert`). A second such limit is a reason to rethink the axis, not to add a second function.

**What the guardrails do not reach.** Links 2 and 3 exempt three shapes. An option with one of them can skip both links and nothing fails. The shapes are:

- the `light`/`dark` leaves under a `Color` (`ResolveThemeDefaults()` fills those)
- a collection that ships empty
- every field of a repeated table that ships no entries (`app_configs`, `layers`)

The exemptions are structural and recomputed from the live defaults on each run. The named allowlist beside each is empty, and adding to it needs a written reason (ADR 0006). If your option has one of those shapes, the reviewer is the only check.

**A built-in mode's section is listed once**, in `ModeSections()` (`mode_sections.go`). The enabled check, the hotkey lookups, the validators and the loader's hotkey merge all read that list, so add a new mode section there. The loader's launcher pruning still names its modes by hand. `TestModeSectionsRegistered` fails when a section with a mode hotkey table is missing from it.

The `neru-add-config-option` skill walks through all of this, plus tests. Fast check: `just test-foundation`.

**Refusing costs the whole file.** A failed `Validate()` replaces the entire configuration with the defaults, not just the offending line. So a check that would refuse a setting the user is living with belongs in the warnings channel. `ValidateWithWarnings` collects warnings, they go out on `LoadResult`, and `neru config validate` prints them. ADR 0002 (`docs/adr/0002-severity-tiered-config-validation.md`) draws the line between the two and explains it. Everything else still refuses loudly and never silently clamps.

**A warning about a derived value names a line, not a field.** Validation reads the configuration the daemon will run on. There, a value `ResolveDerived` wrote looks the same as one the user typed. So a warning about a derived field must first ask which it is before it can name a field the user can fix. `ValidateWithWarnings` takes a `WrittenConfig` (`written.go`) for that, and the loader supplies one from `LoadResult.Written`.

Callers that never loaded a file pass the zero value. The warning then falls back to comparing the resolved value with what would be inferred. That works until someone types by hand exactly what would have been inferred (#1281). `warnGridKeySets` is the worked example. A warning about anything else the derivation writes takes the same route.
