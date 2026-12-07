# Config options get guardrails, not generation

**Status**: accepted

Adding one config option touches nine files before any consumer sees it.
`held_repeat.accel_*` (`ef9e12ca`) is the worked example. Two guides describe
the process. One promises five links and the other seven steps, and they
disagree with each other.

The obvious conclusion is that the chain is too long and should be generated.
That means declaring the option once and emitting the default, the example
line and the documentation row. This repo has already done that once, for
mode flags. `domain/modecmd` holds the descriptor table, `internal/flagref`
renders it, and `just genflagref` writes it into a marked region of
`docs/reference/cli.md`. A guardrail test fails when the page is stale.

We decided **not** to do it for config options. We spent the same effort on
making a forgotten link fail loudly. The four projections stay hand-written.
Four tests in `internal/architecture` make it impossible to forget one
quietly.

The measurement is the part worth recording. It is the whole argument, and it
is not what the file count suggests. Reflecting over the schema and diffing it
against `configs/default-config.toml` gives 350 leaf paths. 185 are written
and 165 are absent, and **161 of those 165 absences are correct**:

- 100 are `config.Color` leaves that `ResolveThemeDefaults()` fills.
- 54 are `app_configs[]` sub-fields of a repeated table with no shipped
  entries.
- 7 are collections that are empty by default.

Four options are missing. The validator ladder tells the same story. There
are 23 `Validate*` methods, and 21 are wired into `ValidateWithWarnings`. The
two absent are `Validate` and `ValidateWithWarnings` themselves. Nothing is
unwired.

So the chain is long, but it is not *drifting* today. Generation would cost a
rewrite of `config.go` and `config_defaults.go`, 1,545 lines, to save typing.
It would also add a code generator on the path that every user's
configuration goes through. Guardrails give the property that actually
failed. **You cannot forget a link without CI saying so.** If the guardrails
turn out to fire often, that is the evidence for generation. We do not have
that evidence yet.

## Considered options

- **Generate the projections from one declaration**, `modecmd`/`flagref`-style.
  This is the strongest option. This ADR exists to reject it on evidence and
  not on taste. Rejected for now on the 161-of-165 measurement. The drift it
  prevents is four cosmetic gaps in an example file. The four links it can
  derive are only half the chain. The platform override, the validator, the
  derivation helper and the cross-field rule are real code that has to be
  written whether or not the schema is declarative. At best it goes from nine
  files to five, not nine to one, and the cost is a generator on the config
  path.
- **Drive defaults from struct tags** (`default:"120"`), the cheapest form of
  generation. Rejected, because it only reaches scalars. The defaults that
  hurt are the ones that are not scalars: `ThemePalette`, hotkey maps, the
  launcher bindings. Every value would also become a string parsed at init.
  That trades a compile error for a runtime one, on the path where a bad
  config already costs the user their whole file (ADR 0002).
- **Restructure the validator ladder into an ordered table**, so plain
  reflection can check that every validator is wired. Rejected *for this
  work*, not on merit. With the ladder measured correct, it would be the only
  production change in an otherwise tests-only sequence. An AST pass gives the
  same guarantee without touching the path. It stays available as a
  readability change. It had one advantage the test does not have. The ladder
  relies on an ordering that is stated only in a comment, and a table would
  make it explicit.

  **Amended (#1270):** that comment named an ordering the ladder did not have.
  Checking macro definitions before macro calls is internal to
  `ValidateMacros`. It says nothing about its position. The position it did
  claim, last, stopped being true when `ValidateModeCommands` was appended
  below it in #1201. What the ladder does rely on is that its two
  whole-configuration walks come last. `TestBindingWalksEndLadder` now
  declares that, so the ordered table has no advantage left over the AST pass.
- **Generate `docs/reference/configuration.md` rows too**, the third
  projection. Rejected on measurement again. The reference documents all four
  of the options missing from the example TOML, so its drift is currently
  zero. Matching a Go field path to a prose table row is the fuzziest of the
  three matches. If generation ever happens, the row becomes an emitted
  artifact and the matching problem goes away.
- **Do nothing and fix the guides.** Rejected because the guides were the
  problem. Both claimed "stale examples break the build", but no test compared
  `DefaultConfig()` to the TOML. The sentence a contributor trusted was false.
  A guide that states a contract nothing enforces is worse than no guide,
  because people believe it.

## Consequences

- **Two of the four tests find nothing on the day they ship, and that is the
  deal.** The validator-wiring check finds zero, and the example checks find
  four cosmetic gaps. Only the explicit-default check has a confirmed defect
  behind it. `Grid.RowLabels` and `Grid.ColLabels` are declared in `config.go`
  and appear nowhere else in `internal/config`. Their real meaning is
  implemented in a consumer (`app/components/types.go:51-57` reads `""` as
  "fall back to `characters`"). A guardrail whose value is preventive tends to
  get deleted in a cleanup two years later. This ADR explains what it was for.
- **The exemption rule is the design, and it will need upkeep.** Two
  structural rules exempt 161 of 165 absences: leaves under a `config.Color`,
  and empty-by-default collections. A future option shaped like a `Color`
  gets the exemption without anyone deciding it should. The named allowlist
  ships empty on purpose. The first entry should be a decision with a written
  reason, and not a line appended to a list that was already in use.
- **`configs/` is a working area, and the tests respect that.**
  `author-config.toml` and `test.toml` belong to the maintainer and are not
  project artifacts. For that reason `embedded_config_test.go` already listed
  the four shipped examples instead of globbing. The new tests import the same
  list. A second copy is the failure mode they exist to prevent.
- **Only `default-config.toml` is embedded.** `configs/embed.go` reaches one
  file. The other three shipped examples are read from disk in tests. Any
  claim that the examples are "embedded and tested" has to say which, and
  `neru-add-config-option/SKILL.md` currently does not.
- **A cross-field rule now has one home.** ADR 0002 built the warnings tier
  for a setting that loads but will not do what it says. Such a setting should
  reach `neru config validate` and not cost the user their file. The first
  cross-field rule added afterwards, `accel_enabled` without `enabled`
  (`loader/load.go:71-79`), went to `logger.Warn` and reaches nothing.
  `warnings.go:16-19` names that as the failure that would make the whole tier
  meaningless. The rule this ADR sets: a cross-field check a user could act on
  is reported through `LoadResult`.
- **Amended (#1453).** The chain is five links now, not four. An option also
  declares which platforms writing it does anything on.
  `TestConfigOptionPlatforms` is a fifth guardrail on the same principle. A
  column nobody wrote cannot be told apart from a forgotten one.

  The fifth link is also the first projection this ADR's reasoning does not
  cover. Its documentation rows *are* generated, into
  `docs/reference/platform-support.md`. They were never a hand-written
  reference row per option. They are one table of the words that are not
  supported everywhere, and there the match this ADR called fuzzy is exact
  (`docs/adr/0013-parity-is-measured-in-words-not-subsystems.md`). Nothing
  else here changes. The default, the example and the reference row stay
  hand-written.
- **Reversing this is cheap, which is why it is worth writing down.** Nothing
  here rules out generation. If a generator is ever built, the guardrails
  become its acceptance tests. The opposite order would be expensive. That means
  generating first and finding out afterwards that the drift being prevented
  was four lines in an example file.
