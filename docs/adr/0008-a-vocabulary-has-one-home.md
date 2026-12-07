# A vocabulary has one home

**Status**: accepted

Two of the vocabularies a person writes into `config.toml` turned out to be
declared more than once. More than one file claimed to be canonical.

The named keys exist in `internal/domain/keyvocab`. It has nine names and a
doc comment saying every producer and consumer must go through it. They also
exist in `validNamedKeys` in `internal/config`, with the full set, Space
through F24. Its comment says every validator, normalizer and key parser
should reference it. They exist twice more in Objective-C. One is the
name-to-keycode dictionary in `keymap_darwin.m`. The other is `specialKeyName`
in `eventtap_darwin.m`, which drops the `Enter`/`Backspace` aliases that the
first copy has.

Nothing holds the four together. `internal/architecture/keyvocab_wire_test.go`
checks only the `__keyup_`/`__modifier_` wire prefixes. The four have
diverged without anyone noticing:

- X11 and Windows never emit `PageUp`, `PageDown`, `Home` or `End`, although
  the validator accepts them.
- macOS numpad Enter reaches comparison as the raw character `"\x03"` and
  matches nothing, while numpad Clear arrives as `"\x7f"` and fires a
  `delete` binding.
- Linux emits `Insert`, which the validator rejects.

Every one of these fails silently. That is what happens to a vocabulary
written four times.

Those four are the state this ADR was written against, and three are now
fixed.
The navigation keys reach X11 and Windows (#1382). The macOS numpad folds to
named keys (#1377). `Insert` validates everywhere (#1390). The description above
is kept as written, because the decision below was made against it, and
because the pattern it describes outlived the instances. `Insert` then became
an accepted spelling that X11, Windows and macOS all dropped. That is the same
failure in the other direction. X11 and Windows emit it now (#1392), and macOS
is the one backend left. That one is not the same failure. Carbon declares no
Insert virtual key code, so it is the documented F21 to F24 gap under another
name.

The element roles have the opposite shape. They have one real home, the
`RoleVocabulary` table in `internal/domain/element`, with per-platform
coverage tests on the AT-SPI and UIA columns. Their spelling looks like a
mistake. The platform-neutral `Role` constants are AX strings, and the Windows
backend emits `"AXUnknown"` and `"AXWindow"`.

We decided both questions the same way. **A vocabulary, meaning a closed set
of names Neru promises to recognise, is declared exactly once, in Go. Every
other appearance is a projection of that declaration or a pin against it.**

For the named keys the home is `internal/domain/keyvocab`, which absorbs
`validNamedKeys`. The validators and normalizers in `internal/config` and all
three taps read it. The Objective-C copies get pins in ADR 0007's inventory.
For the element roles the home stays where it is, and the AX spelling stays
the interchange spelling. `CONTEXT.md` defines *Vocabulary*.

## Considered options

- **Generate the native tables from the Go declaration.** The architecture
  review proposed this. Rejected, because it would be this repo's first
  `go:generate`, and ADR 0007 already chose the other answer three times. When
  the second implementation is in another language, add a pin. Do not delete
  or overwrite it. The name tables are a small part of the `.m` files they
  live in. A generator would have to take over the whole file to write that
  small part.
- **Let `internal/config` keep the key names.** This is defensible. The
  spellings are part of the user-facing config, and `validNamedKeys` is the
  copy that runs today. Rejected for three reasons. The domain already holds
  the words for the other vocabulary (roles live in `internal/domain/element`,
  which the config validators import). The Linux and Windows taps already
  import `keyvocab`. And config may import domain, while domain must not
  import config.
- **Invent a neutral role spelling.** Renaming `RoleButton = "AXButton"` to
  something platform-free touches ~30 sites for zero user-visible change.
  Every mapping table, docs row and diagnostic message would change with it.
  The AX spelling became the interchange spelling by being first. A UIA
  backend emitting `"AXUnknown"` is surprising only once, and this ADR records
  why.

## Consequences

- `keyvocab` absorbs `validNamedKeys`, and the competing canonical comment is
  removed, so a named key is added in one place. `Insert` joins the set,
  because evdev and Wayland emit it today and the validator rejects it. That
  is the same shape as the documented F21 to F24 gap. `CapsLock` is declined.
  It behaves like a modifier, with per-platform semantics nobody has asked
  for.
- The silent parity failures above are bugs, not vocabulary decisions, and
  are fixed as bugs. X11 and Windows emit the navigation keys. macOS folds
  numpad keys to named keys, the way Wayland already folds `KP_Enter` to
  `Return`.
- The macOS name tables become the first string-list pins in ADR 0007's
  inventory. They are checked against the one Go declaration and against each
  other, since one Objective-C copy has aliases the other drops.
- `RoleDiagnosticNoNativeEquivalent` reaches the ADR 0002 warning tier.
  `neru config validate` no longer prints "Configuration is valid" for an
  entry that resolves to nothing on the running platform and shows up only in
  `neru roles --explain`.
- The stale role examples in CLI help (`AXButton,AXLink`, a spelling that is
  now a fatal diagnostic) are fixed. The docs guard now also covers CLI help
  strings, so the vocabulary's own documentation cannot point a person to a
  fatal spelling again.
- Deliberately unpinned: `shouldPrefetchActions` and `interactiveLeafRoles`.
  Both are heuristics. If they disagree with config, an equivalent fallback
  limits the damage, so divergence costs a round-trip and not a hint. A pin
  would freeze a heuristic as if it were a contract.
- One fact was only half resolved while this ADR was reviewed. The macOS SDK
  declares `AXSearchField`, `AXToolbarButton`, `AXSwitch` and `AXTabButton` as
  *subroles*, and Neru's matching compares role only. A live AX probe
  (2026-08-09, Safari and System Settings) confirmed two of the four in
  practice. Search fields report `AXTextField / AXSearchField`, and SwiftUI
  toggles report `AXCheckBox / AXSwitch`. So the `search_field` and `switch`
  vocabulary entries match nothing on macOS. They work today only because
  `text_field` and `checkbox` are also defaults. `AXToolbarButton` and
  `AXTabButton` are unprobed (no app with those controls was running). The
  fix is a mapping-table change, with the AX column learning about subroles.
  It is not a change to this rule.
