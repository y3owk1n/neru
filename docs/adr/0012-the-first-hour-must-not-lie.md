# The first hour must not lie

**Status**: accepted

The last section of an architecture review audited a new contributor's first
hour: land, build, orient, change, verify, ship. It produced two lists. One
was things the repo says that are not true. The other was things large Go
projects have that this one does not: an `examples/` directory, golden-file
tests, a `just dev` hot-reload loop, a `nix develop` devShell, commitlint, a
path-based auto-labeler. The second list is longer and easier to act on, and
it is worth nothing.

So we decided on a criterion instead of the checklist. **The first hour must
not lie.** A newcomer's first hour is a series of promises: the README's, `just
--list`'s, the PR template's, Quick Start's. The contributor reads each one
before they have any evidence to judge it by.

A missing thing is found for free and worked around. Nobody clones a repo,
finds no `examples/` directory, and loses an evening. A false statement is
found only by acting on it, and it uses up trust that has not been earned
yet. So a promise the repo already makes and does not keep ranks above any
promise it has not made.

The false statements were real, and none of them were features.

- `just --list` was wrong for twenty-six of fifty-three recipes.
  `DEVELOPMENT.md` names it under *Verify* as the way to see what the project
  can do. `just` takes only the last contiguous comment line before a recipe,
  and this justfile writes rationale paragraphs there. `build` listed itself
  as "*X11/Wayland native backends). Windows currently builds with CGO
  disabled.*", `list-foundation-packages` as "*check could see.*", and `test`
  as a fragment that opened on an unmatched backtick.
- Four documents called `just ci` "exactly what CI runs". It runs the right
  six recipes, but on one host out of the three CI gates on.
- Two documents linked newcomers to a `good first issue` query that returned
  nothing. The label exists, and none of the eight open issues have it.
- `DEVELOPMENT.md` said Devbox "provides every tool pre-configured". On Linux
  it does not pull the `-dev` outputs a CGO build needs.
- A green `just test-unit` printed 9,782 lines to say `ok`.

The criterion also ruled out five of the review's own twenty claims. That is
the other half of its value.

- `lint-cross` and `test-linux` were said to appear in zero markdown files.
  They appear in three. `docs/contributing/porting.md` now shows the
  hand-rolled `CGO_ENABLED=0 GOOS=linux golangci-lint run` with a caveat
  paragraph, and names `just lint-cross` as the real check.
- The Linux build dependencies were said to live only in `ci.yml`. They have a `## Build
  dependencies` section in `LINUX_SETUP.md` with apt, dnf and pacman lists.
- The review said there was no human first-PR walkthrough.
  `CONTRIBUTING.md` has a seven-step one that already includes the
  Accessibility-permission warning.
- The two best onboarding documents were said to be reachable only through a
  section headed *AI-Assisted Contributions*. Step 3 of that walkthrough links
  `AGENTS.md` directly.
- `nix develop` was said to fail. It does, but no document in the repo has
  ever suggested running it. `flake.nix` is a distribution flake: `packages`,
  `overlays`, and the darwin, NixOS and home-manager modules. It is for people
  installing Neru. A promise that was never made cannot be false.

## Considered options

- **Work through the OSS-parity list.** Each item is a defensible afternoon,
  and the total is a repo that looks like other repos. It has no stopping
  point and no argument for any single entry. The review's own list included
  `examples/`. This repo has that under the name `configs/`, five files,
  linked from the README. A checklist built by comparison cannot tell you
  that.
- **Fix everything the audit found.** Attractive, and the reason this ADR
  exists. A quarter of the findings were already false five days after they
  were written. The criterion tells you which quarter without re-auditing.
  Fixing all twenty would have re-broken two things #1438 had just repaired.
- **Define the criterion as "anything that costs a newcomer time."** Too wide
  to decide anything. A missing hot-reload loop costs a newcomer time on every
  iteration forever, but it is still not a lie. Treating the two as one
  category is how the parity list gets back in.

## Consequences

- **Recipe documentation is declared, not inferred from layout.** The
  twenty-six wrong entries were not typos. Every comment block was accurate
  prose about the recipe below it. The mechanism was wrong. Which line `just`
  reads depends on where someone put a blank line. So the listed text drifts
  whenever the rationale is edited, silently, in a command no test runs.
  `build` had already tried the layout fix (a blank line mid-block) and still
  rendered wrong, because its summary was on the far side of the blank.

  So recipes now have an explicit `[doc('…')]` attribute (`just 1.54.0`,
  pinned in `devbox.json`), and the prose comments stay where they are. This
  is the *Option* entry in `CONTEXT.md` applied to the build system. There is
  one declaration, and the rendered list is generated from it.
- **It earns a guardrail, by ADR 0011's test.** With the list wrong, the
  justfile parses, every recipe runs, `just lint` is silent and every test
  passes. That is how it stayed wrong for months.

  The guardrail is `internal/architecture/justfile_doc_test.go`. It reads
  `justfile` as text. It fails on a public recipe with no `[doc('…')]`, an
  empty summary, or a summary over eighty characters, as ADR 0011 prescribes
  for `internal/architecture`. It does not shell out to `just`, so it works on
  every leg whatever is installed.

  The eighty is a cap on the summary *text*, not on the rendered line. `just`
  pads the signature column to the widest signature in the file. A
  rendered-width rule would tie every recipe's result to the longest one, and
  an eighty-column budget would leave twenty-four characters for the summary
  itself.
- **`-v` comes off the unit recipes and stays on the integration ones.** The
  obvious split (quiet locally, verbose in CI) is not available. `test-ci` is
  a composition of `test-foundation test-unit test-race-unit
  test-integration-ci`, not its own `go test` invocation, so there is no seam
  between the two audiences.

  So the real question is which suites gain anything from `-v`, and the unit
  ones do not. `go test` prints a failing test's name and full output without
  it. On a green run `-v` is 100% of the 9,782 lines, and on a red one it is
  noise around the part that matters.

  The integration recipes keep it. They run `-p 1` serialized, skip a lot on
  headless runners, and have hung. There the per-test line shows progress, and
  it is hundreds of lines, not thousands. This asymmetry is deliberate.
- **`just ci` gains `check-cross` and keeps its promise modest.** A CGO-off
  type-check of the Linux and Windows builds takes seconds and needs no
  Docker. It catches the most common cross-platform failure, a build break in
  a tagged file.

  `lint-cross` and `test-linux` are deliberately *not* added, because they
  need a running Docker daemon. Making the documented pre-push gate fail on
  missing infrastructure is the first-hour failure this ADR is about.

  The prose in `AGENTS.md`, `CONTRIBUTING.md`, the PR template and the recipe
  comment already says "on your host only, where CI runs them on three". That
  wording is the contract. `check-cross` narrows the gap it admits to, but
  does not close it.
- **A link to an empty query is deleted, not relabelled.** Two documents
  pointed at a `good first issue` filter with nothing behind it. Curating
  starter issues is real editorial work with no deadline. Deleting a link that
  lies takes two lines.

  The tempting middle option is labelling existing issues to make the link
  true. That is worse than either. Most of what is left in the backlog is
  architectural. A hard issue with that label is a lie the newcomer finds only
  after spending the evening. `CONTRIBUTING.md`'s *Good First
  Contributions* section keeps its other half. That half names real starter
  areas and points at `CROSS_PLATFORM.md`'s *Contributing safely*.
- **Conventional commits stay unenforced, and the PR template stops pointing at
  the wrong artifact.** Release Please ships the subject verbatim, so a
  malformed subject is user-visible. But the maintainer squash-merges, and
  Release Please reads the squash *title*, not the commit messages on the
  branch. The person who types that title is the gate.

  A PR-title action would re-check what a person checks anyway, at the cost of
  a CI job and a third-party dependency. Commitlint would also fire on WIP
  commits that get squashed away. The template's "Commit messages follow
  conventional commits" is restated to name the title.
- **Declined, so they stop coming back:**
  - `examples/` (exists as `configs/`)
  - golden-file tests (no current test wants one, and a pattern adopted for
    parity is a pattern nobody follows)
  - a `just dev` hot-reload loop (`DEVELOPMENT.md` already explains why the
    daemon-and-CLI shape makes it awkward, and offers the `entr` snippet)
  - a `nix develop` devShell (`devbox shell` is the documented path,
    `flake.nix` is for distribution, and a second dev environment is a second
    thing to keep true)
  - commitlint
  - the path-based auto-labeler (41 labels, applied by one maintainer)
  - a README table of contents (GitHub renders an outline for every markdown
    file, so a hand-kept copy is a second home for the heading list)
- **No new word in `CONTEXT.md`.** Every earlier review in this series added
  one, and this one deliberately does not. The glossary names Neru's domain,
  such as hotkeys, frames, bridges and vocabularies. It also has two words
  about the repo's own practice, *Contract* and *Guardrail*. Those earn their
  place because guardrail failure messages cite them. "The first hour" is a
  policy about documents. Putting it in the glossary would make the glossary a
  place where policies live, and the file's own header warns against that
  drift.
