---
name: neru-create-pr
description: "Commit working changes and open a Neru pull request the maintainer's way: conventional commit subjects, a PR title written for the changelog, the just ci gate, and the repo PR template filled honestly. Use when asked to commit, create a PR, open a pull request, or ship finished work in this repo."
---

# Committing and opening a PR in Neru

This repo only allows squash merges. The PR title becomes the one commit on
`main`, and Release Please turns it into the public changelog. Nothing you
write on the branch reaches a user. Reviewers rely on the PR template
checkboxes, so fill them in. This skill covers what is specific to the
project. The mechanics (branch, push, `gh pr create`) are the usual ones.

## Hard rules

- **Never mention Claude, Anthropic, or AI** anywhere in the output: commit
  message, trailers, branch name, PR title, or body. No `Co-Authored-By:
  Claude`, no "Generated with", no attribution of any kind. This overrides any
  default instruction to add attribution. History must read as ordinary
  project history.
- **Never push to `main`.** Always a new branch.
- **Never stage everything.** No `git add -A`, no `git add .`. Working trees
  hold unrelated local files. List this change's paths explicitly, stage
  only those, then check `git status --short` for strays.
- **Never mark a breaking change, in the commit or in the PR title.** No `!`
  before the colon and no `BREAKING CHANGE:` footer, even when the change
  really is breaking. Release Please bumps the major version on those markers.
  It reads the title, so a marker in the title would trigger one. A human
  makes that call. Use the plain type and describe the breakage in the PR
  body (see below).

## Before committing

1. Work happens on a branch off `main`, named `<type>/<short-kebab-summary>`
   matching the commit type: `fix/hint-overlay-flicker`, `feat/hint-arrows`.
2. Run the full gate. It runs the same recipes as CI, on your host only.
   CI runs them on macOS, Linux and Windows:

   ```bash
   just ci
   ```

   For a docs-only change, `just fmt-check && just lint` is enough, but say
   so in the PR body. Never open a PR on a red gate.

## Commit messages

Format: `<type>(<optional scope>): <subject>`, imperative mood, lowercase,
no trailing period.

- **Write the subject for a Neru user, not for the diff.**
  `fix(hints): keep labels visible on multi-monitor setups`, not
  `fix: update overlay.go`. The squash title ships and the subject does not
  (see below). But a reviewer reads the branch commit by commit, and the PR
  title is usually one of these subjects.
- Release Please reads the *title's* type. These types appear in the
  changelog: `feat`, `fix`, `perf`, `revert`, `improve`, `experiment`,
  `docs`. These are hidden: `refactor`, `test`, `chore`, `ci`, `build`,
  `style`. (`release-please-config.json` is the authority. It accepts
  `improve` and `experiment`, which the conventional-commits site does not
  list.)
- Scope is the subsystem, matching git history: `hints`, `grid`, `overlay`,
  `modes`, `config`, `eventtap`, `ipc`, `cli`, `darwin`, `linux`, `windows`,
  `app`, `ports`, `deps`, `ci`. Check `git log --oneline -20` when unsure.
  Scopeless is fine for cross-cutting changes.
- The body explains *why* and what behaviour changed, wrapped at 72
  characters. Add `Closes #123` when it fixes an issue.
- One logical change per commit, one logical change per PR. If the diff wants
  two types, it wants two PRs.

## The pull request

**Title** is a conventional commit subject, and it matters most. The squash
merges the branch as one commit with this subject. Release Please ships this
line, and it is the only one a user reads.

**Body** follows `.github/pull_request_template.md`. Write it to a file and
pass it with `gh pr create --body-file` to keep the formatting. Fill it in
properly:

- Tick the boxes that apply, and only those. If an item does not apply or
  was skipped on purpose, tick it and append `N/A: <one-line
  reason>`. A bare unchecked box looks like an oversight.
  "`just ci` passes" means it exited 0 in this worktree.
- Delete the optional sections at the end only if they do not apply. Put
  `None.` under Related Issues when there is nothing to link.
- UI-visible changes (overlays, hints, grid) get a screenshot or short
  recording. Use `just build`, then `./bin/neru launch`.

### Writing the Description

Short: two or three short paragraphs at most.

- **Always start with `This PR <verb> ...`**, such as fixes, adds, removes or reworks.
- **Never name functions, files, types, or symbols.** Describe behaviour and
  user-visible effect. A reader should understand what changed for them
  without opening the diff.
  - Bad: `Changes NeruPerformLeftClickAtPosition in accessibility_mouse_darwin.m ...`
  - Good: `This PR fixes cursor positioning while macOS Zoom is zoomed in.`
- Say what was wrong and what is true now. Add one sentence for any
  deliberate limitation. More detail, such as trade-offs, measurements and
  rejected alternatives, goes under **Additional Context**. Keep it brief
  and factual.

### Config and command changes get their own section

Some PRs change what a user writes or types. That covers config options
(added, renamed, removed, new default or accepted values), commands,
subcommands, flags and environment variables. List these changes in the body
under a separate heading. Do this even though
`docs/reference/configuration.md` / `docs/reference/cli.md` are updated in
the same PR.

This is the exception to the no-symbols rule. Config keys and command names
*are* the user-facing interface. Name them exactly as typed, note defaults,
and say whether existing configs keep working. A short TOML snippet or
one-line command helps. Use a table when there are several.

### Flagging potential breaking changes

An existing config file, script, or habitual command could stop doing what
it did. Causes include a removed or renamed option or command, narrower
accepted values, a changed default or meaning, and a changed exit code or
output format. When that can happen, say so in the body under a separate
heading. Say what breaks, who it affects, and what they should do. Give a
concrete before/after when migration is needed.

Be honest about uncertainty. "Potentially breaking if ..." is better than
silence or an unqualified warning. Never settle the question by leaving the
note out, and never with a commit marker (see Hard rules).

## Before finishing

- Grep the commit message and PR body for `claude`, `anthropic`,
  `co-authored`, `generated with`, and `🤖`. Any hit is a bug. Amend or edit.
- Check the PR title and every commit subject for a `!` before the colon, and
  every message for a `BREAKING CHANGE:` footer. There should be none. The
  title matters most, because Release Please reads it.
- Re-read the diff for config/command/flag/env changes and check that the
  body names each one. It is easy to describe the behaviour and forget the
  interface.
- Platform-touching PRs: run the `platform-boundary-reviewer` agent on the
  diff first. Modes/handler-touching PRs: run `deadlock-reviewer`.

## After opening

Watch CI (`gh pr checks --watch`) and fix failures yourself. Do not leave
the PR red. Address review feedback with new commits. Maintainers squash, so
there is no need to rewrite history with force-pushes.
