# A contract earns a guardrail when its breach is silent

**Status**: accepted

The seven `AGENTS.md` files hold 142 normative statements between them.
Twenty-six have a test in `internal/architecture` that fails when they are
broken. Seventy-nine more could have one and do not. Thirty-seven are
judgement calls that no test can check.

An architecture review proposed turning each stated contract into a guardrail
test. Counted properly, that is seventy-nine tests, in a suite where the
assertion is the cheap part. The house pattern has four parts:

- an assertion
- a comment naming the real bug it prevents
- a companion test that fails when its exemption list stops being real
- a floor assertion, so the walk cannot silently match nothing

Adding all of them would roughly double a package that is already 11,626
lines. It would also say nothing about which sentences of the next contract
deserve the same.

So we decided on a criterion instead of the backlog. **A contract earns a
guardrail when breaking it is silent to CI**. That means the code compiles,
`just lint` passes, every test passes, and the breach ships anyway. And
**where prose and code disagree, the code is presumed right and the prose is
restated, unless the breach is user-visible**. In that case the contract was
real and the code is the defect.

Both halves came from questioning the review's own evidence. Five of the
seven contract violations it listed did not hold up against the code.

- Cocoa's coordinate flip is stated at two different scopes. `AGENTS.md` says
  "inside the darwin adapter", which the code satisfies.
  `internal/adapter/platform/AGENTS.md` says `accessibility_screen_darwin.m`
  "only", which the code has never satisfied. So the finding was two
  sentences disagreeing, not fifteen bad call sites.
- The permission stubs that return `true` return what
  `internal/ports/system.go` specifies for a platform with no such gate.
  Making them "loud" would have caused an endless re-prompt loop, which the
  same file warns against.
- The Linux file slots the review found unused are in constant use, with the
  redundant OS token dropped. The exemption is printed four lines below the
  table the review quoted.
- The eight `.m` files with no header publish sixty-three entry points, and
  each one is declared in its subsystem's header.

In each case the cheap, correct change was to the sentence.

The one finding that held up is what the second half is for. Two independent
compositor detectors disagree in a real session. A `sway` daemon launched
without `WAYLAND_DISPLAY` in its environment runs on X11 while `neru info`
reports `display_server: wayland`. An ungated probe also writes a KWin script
to disk on X11 sessions. That is user-visible, so the code changes, not the
prose.

## Considered options

- **Give every stated contract a guardrail.** This was the review's proposal,
  and the reason this ADR exists. It has no stopping point. The seven files are
  prose written to be read, and they mix binding rules with guidance in the
  same bullet. Root `AGENTS.md` puts "Latency is the product" and "Prefer
  fixing the default" in a list that a reader would otherwise take as
  mechanical. Testing all of it means either testing the untestable or making
  an unstated judgement call seventy-nine times.
- **Test only what has already been broken.** Attractive, but rejected. It
  forbids adding a check when a convention is introduced. That is when the
  check is cheapest and the meaning is freshest. ADR 0007's language-boundary
  checks are the standing counterexample. Most of them guard copies that have
  never diverged, and their value is that they cannot.
- **Define "silent" as silent to the user.** This is the intuitive reading,
  and it is wrong here. A lock-order inversion in `internal/app/modes` hangs
  the application. That is obvious to whoever is using it, and invisible to
  every check that runs before it ships. Under this reading the four
  highest-consequence contracts in the repo would not qualify. That is the
  wrong way round.

## Consequences

- **The criterion is meant to rule things out.** A `Neru*` entry
  point defined in a `.m` and declared in no header is not silent. Since
  version 16, Clang errors on a call to an undeclared function by default. The
  repo passes no extra `-W` flags, so the simple breach fails the build
  and names the symbol.

  What *is* silent is the same definition with its prototype written somewhere
  else. That could be the calling `.m`, a cgo preamble (there is already
  precedent in `internal/adapter/platform/darwin/keymap.go` and `bridge.go`),
  or another subsystem's header, where `overlay.h`'s existing thirty-one entry
  points would hide one more.

  So the guardrail ADR 0009 promised is justified, but its target is narrower
  than that ADR's wording. It is a non-`static` `Neru*` definition whose
  declaration is anywhere except its own subsystem's header. A check that only
  asked "is it declared somewhere" would do nothing.

  Six such definitions exist today and all six are `static`, so the check
  passes from the start. A seventh, `_NeruEnableCursorInBackground` in
  `internal/adapter/platform/darwin/overlay_darwin.m`, is `static` too but is
  outside the check for a different reason. Its leading underscore puts it
  outside the `Neru*` PascalCase naming contract. That is why
  `internal/architecture/darwin_entry_point_headers_test.go` counts six.
- **Some contracts are half-covered, and the guardrail takes the other half.**
  `exhaustive` is enabled and fires on an *incomplete* switch over
  `domain.Mode`. A complete one lints clean, and a complete switch is what a
  careful contributor writes. So the guardrail for
  `internal/app/modes/AGENTS.md:18` targets the case the linter cannot see,
  and says so.
- **Restoring the compiler beats writing a guardrail.** The strongest case
  found is `internal/app/modes/AGENTS.md:8`, which lists four
  `ports.OverlayPort` methods the handler must never call. The file records
  that the compiler used to enforce this, that #1213 ended that arrangement,
  and that nothing replaced it.

  The handler now holds the full port, and all four methods are on it. The
  mocks are counter no-ops that can neither deadlock nor fail. So no existing
  test would catch the call, even at runtime.

  Where a narrower consumer-side interface can bring back the compile error,
  that is better than any test. It deletes the contract instead of checking
  it, and a deleted contract cannot go stale. Write a guardrail only when the
  type system cannot be made to enforce the rule.

  Here it can. The port has twenty-seven methods. ADR 0003's figure of eleven
  is stale, because the mode surfaces were added to it in #1210 to #1213.
  `internal/app/modes` calls thirteen. That set does not overlap the forbidden
  four, and it is coherent by itself: frames, grid updates, hint search,
  keyboard capture, the flush and the active screen. The indicator primitives
  are left to the services that own them. Lifecycle and theme are left to the
  composition root.

  Nothing in the package asserts or switches on the field, so the narrower
  type costs the composition root nothing. `MockOverlayPort` satisfies it
  structurally. The interface is declared at the consumer, which is already
  this repo's documented idiom. `internal/app/keybinding/hotkey.go` says so
  directly, and `internal/app/modes/monitor.go` does it inline. It is not
  named `*Port`, because that suffix belongs to `internal/ports`.
- **A sentence may claim a guardrail only by naming it.** The failure of this
  kind that the review turned up was not an unenforced rule but a false one.
  `AGENTS.md:78` said every platform stub gets a contract test, when three
  existed against thirty-eight candidates. `internal/config/AGENTS.md:5` said
  three of the four config links are guarded, when it was two links checked by
  three tests.

  A sentence that claims enforcement it does not have is worse than one that
  claims nothing, because it stops the reader from checking. So an
  `AGENTS.md` may say a test exists only by naming it. A guardrail checks that
  every such name resolves to a real test function, and several sentences
  already name tests. Neither of the two sentences above could pass that rule.
  The test each implies has no name to give, because it does not exist. Both
  were restated to say what is checked (#1432, #1428), which is the outcome
  the rule is for.
- **The link points from the test to the prose, never back.** This was already
  the house style. It is recorded here so it stays that way. The failure
  message names the offending file, states the rule in the imperative, and
  cites the document that states it, as `layering_test.go` and `ports_test.go`
  do.

  No test parses `AGENTS.md` prose. No `AGENTS.md` sentence is annotated with
  the name of its test, except under the rule above. The index of what is
  executable is `internal/architecture/doc.go`. `doc_inventory_test.go`
  already checks it against the directory in both directions.
- **Lint where the rule is one node, and test where it is a relationship.**
  Both tools are available and they are not interchangeable.

  `gocritic`'s `ruleguard` is enabled in `.golangci.yml` with no rules file,
  so it loads nothing and fails open. Setting it up costs a module dependency
  that `govulncheck` can never produce a finding on and dependabot will bump
  weekly. Its DSL matches one syntactic node with a type filter. That fits "no
  `switch` whose tag is `domain.Mode`". It cannot express "every `Unlock` is
  deferred by the method that took the lock". It has no state across matches,
  no ancestry above file scope, no call graph and no CFG.

  On the other side, `nolintlint` is enabled but not configured, so
  `require-explanation` is off. Fifty-three of ninety-six suppressions in
  `internal/` give no reason, and CI is green. One bare comment silences a
  lint-enforced contract. Silencing a test takes a reviewable diff.

  `max-issues-per-linter` is not an argument either way. Truncation limits the
  report but never the exit code, so a branch that breaks a lint rule sixty
  times still fails CI. Local coverage is a weak argument too.
  `just lint` sees only the host's build tags, but CI runs it natively on all
  three operating systems. The remaining holes are the tags no runner sets,
  `race` and the non-host `GOARCH`. Lint never reaches those.
  `internal/architecture` covers them on any leg, because it reads the tree as
  text.
- **The reason for the One Rule's double enforcement is written down.** Four
  places say that `depguard` and
  `internal/architecture/dependency_boundary_test.go` both enforce it. None
  says this is deliberate or why. The reason can be inferred from both comment
  blocks, and it is worth stating. `depguard` matches directories, so it is
  only sound because of `TestPlatformPackageTags`, a Go test with no lint
  equivalent. The test is primary, and the lint rule gives fast feedback.
