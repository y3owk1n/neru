---
name: neru-file-issue
description: "File a Neru bug report or feature request that matches the repo's issue forms: duplicate check first, every required field filled with real diagnostics, correct labels. Use when asked to open, file, or draft a GitHub issue for Neru. Not for pull requests."
---

# Filing an issue in Neru

Blank issues are disabled (`.github/ISSUE_TEMPLATE/config.yml`), so every
issue goes through a form. An issue an agent files must have the same fields
the form requires. `gh issue create` skips form validation, so you have to
check the fields yourself.

## Always, before filing

1. **Search for duplicates.** The forms ask humans to confirm they did this,
   so really do it: `gh issue list --search "<keywords>" --state all`, plus
   discussions for feature ideas. If you find one, comment there instead of
   filing.
2. **Send non-issues elsewhere.** Questions and config help go in
   Discussions. Linux porting talk goes in discussion #559. For "is this
   supported yet", see the Platform Support matrix in
   `docs/reference/platform-support.md`. Do not file an issue for these, even
   if the user asked for one. Say so and offer the right place.

## Bug report (`--label bug`)

Mirror `bug_report.yml`'s fields as markdown sections, all of them:

- **Neru version**: real output of `neru --version`, never guessed.
- **Operating system** and **OS version** (`sw_vers` on macOS, distro and
  compositor on Linux, since behavior differs across X11/wlroots/KDE/GNOME).
- **Navigation mode**: hints / grid / recursive grid / scroll / n.a.
- **What happened / What did you expect**: observed vs expected, concrete.
- **Steps to reproduce**: numbered, from `neru launch`, minimal.
- **Config (relevant sections)**: only the TOML sections involved, fenced as
  `toml`. Strip anything personal (macro contents, exec commands).
- **Screenshots / recordings** and **Additional context** when they help.
  For capability or permission bugs, `neru doctor` output is the most useful
  evidence.

The form warns that many features are unimplemented on Linux and Windows on
purpose. If `neru doctor` reports the capability as `stub`, it is a roadmap
item, not a bug. Check the matrix before filing.

## Feature request (`--label enhancement`)

Mirror `feature_request.yml`:

- **Category**: one of Navigation, Mouse actions, Configuration, CLI / IPC,
  UI / Overlays, Performance, Platform support (Linux / Windows), Other.
- **Target platform**: All platforms / macOS / Linux / Windows.
- **Problem or use case**: the need, not the mechanism. Maintainers judge
  the request by this section, so write it first and with the most care.
- **Proposed solution**, **Alternatives considered**, optional
  **Screenshots / mockups**.
- **Contribution**: state whether a PR will follow.

## Filing

Draft the body and show it to the user before creating the issue. It posts
publicly under their account. Then run:

```bash
gh issue create --title "<concise, user-facing summary>" --label bug --body-file <draft>
```

Write the title like the rest of the tracker: a plain sentence, no
conventional-commit prefix, no trailing period.

The forms add `bug` / `enhancement` automatically. `gh` does not, so pass it
yourself. Also add the labels the forms do not cover:

- `platform: macOS` / `platform: linux` / `platform: windows` or
  `cross-platform`
- the matching `area: *` (`overlays`, `event-tap`, `hotkeys`,
  `accessibility`, `cli`, `config`, `domain`, `ipc`, `ui`, `infra`)
- `stub implementation` when the request replaces a `CodeNotSupported` stub

`gh label list` is the authority.
