# AGENTS.md — Neru Agent Guide

This file is the shared source of truth for any AI agent working on this repo (Claude Code, Codex, Copilot, Cursor, etc.). `CLAUDE.md` is a symlink to this file, so edit here, never the symlink.

Area-specific contracts live in nested `AGENTS.md` files. Read the nearest one (and its parents) before editing there: `internal/app/modes/`, `internal/config/`, `internal/adapter/overlay/`, `internal/adapter/platform/` and its `darwin/` and `linux/` subdirectories. Personal overrides go in gitignored `AGENTS.local.md` / `CLAUDE.local.md`.

Neru is a keyboard-driven, mouse-free navigation tool (hints / grid / recursive grid / scroll modes) written in Go. It has native bridges per platform (Objective-C on macOS, X11/Wayland/evdev on Linux, Win32 on Windows). All three platforms are stable. What differs is in `docs/reference/platform-support.md`.

## Product Direction

Neru is a free, open-source mouse replacement that makes every pointer action reachable from the keyboard, instantly. Judge features and fixes against these properties (current intent: `docs/project/roadmap.md`):

- **Latency is the product.** The event tap sees every keystroke. A correct feature that makes activation or key handling feel slower is a regression.
- **Good defaults over per-app hacks.** No hardcoded per-application workarounds. When app X doesn't work, the answer is better defaults plus user-configurable roles/filters.
- **Grid modes stay accessibility-independent.** They exist because accessibility trees are unreliable. Never make them depend on element detection.
- **Privacy is absolute.** Neru observes every keystroke and on-screen element. No telemetry, no accounts, and nothing logged beyond what Conventions allows.
- **Config is the interface, but every option is a cost.** A new option is accepted only when no single default is right for everyone. Prefer fixing the default.
- **Reliability beats features.** Startup, reload and mode transitions that fail loudly and recover cleanly matter more than any new capability.

When a feature doesn't clearly fit, park it in a GitHub Discussion instead of implementing it. Narrowing scope is a maintainer decision.

## Domain Concepts

- **Mode**: navigation context (hints, grid, recursive_grid, bisect, scroll, monitor_select, vim, or idle when none is active)
- **Port / Adapter**: interface in `internal/ports` / its implementation in `internal/adapter`
- **Semantic role**: platform-neutral role name in `hints.clickable_roles` (`button`, `text_field`), resolved to native vocabulary (AX / AT-SPI / UIA) at config load. Native roles use prefixes (`ax:`, `atspi:`, `uia:`). See `internal/domain/element/vocabulary.go`

## Commands

Everything goes through `just` (`just --list` shows the full set). `oku sync && oku allow` provides the toolchain.

```bash
just build              # dev build -> bin/neru; no `just run` — build then ./bin/neru launch
just build-darwin       # or build-linux / build-windows [ARCH]
just test               # unit + integration, desktop-safe; test-desktop adds the cursor/keyboard-driving tests
just test-foundation    # fast cross-platform-safe slice (config, action, ports)
just lint               # golangci-lint + clang-tidy on .m files (macOS)
just fmt                # golangci-lint fmt, then clang-format on .h/.m/.c
just genman             # man pages via ./cmd/genman
just genflagref         # mode-flag reference in docs/reference/cli.md via ./cmd/genflagref
just gensupportref      # platform-support table in docs/reference/platform-support.md via ./cmd/gensupportref
just genhookref         # hooks tables in docs/reference/configuration.md via ./cmd/genhookref
```

Pre-commit gate: `just fmt && just lint && just test && just build`.

Before pushing, run `just ci`. It runs the recipes CI gates on, on your host only. It adds `vet`, `test-foundation`, `check-cross`, `vuln`, and a **unit-only** `-race` pass. `just test-all` runs integration under `-race`. CI runs the full set on macOS, Linux and Windows. `check-cross` is the only step that checks the other two targets. `docs/contributing/development.md` says what it covers and what it does not.

Single test: `go test -run TestScrollMode_HandleKey_DoesNothing ./internal/app/modes/`. Integration tests need `-tags=integration`.

## Architecture

Hexagonal (ports and adapters). Domain and application logic are pure Go. Every OS capability is an interface in `internal/ports` implemented by an adapter in `internal/adapter`.

```
client              public Go client for the IPC protocol, importable by other programs
cmd/neru            entry point (main_darwin.go calls runtime.LockOSThread for Cocoa)
internal/cli        Cobra commands; most just send an IPC request to the daemon
internal/app        wiring, lifecycle, modes, services, IPC controller
internal/domain     pure logic: hint, grid, recursivegrid, element, action, state, event, modecmd, parity
internal/ports      interface contracts + `mocks/`
internal/derrors    the shared error vocabulary
internal/flagref    renders the mode-flag reference in docs/reference/cli.md from the modecmd descriptor table
internal/supportref renders the platform-support table in docs/reference/platform-support.md from the declarations
internal/hookref    renders the [hooks] tables in docs/reference/configuration.md from the event catalog
internal/describe   joins the vocabularies into the manifest `neru describe` and the describe IPC command return
internal/adapter    adapters: accessibility, eventtap, hotkeys, overlay, ipc, vision, systray, platform/*
internal/config     TOML schema, defaults, validators, theme (+ loader)
internal/architecture   guardrail tests for package boundaries
```

Hard rules that apply everywhere:

- **The One Rule**: non-darwin-tagged code must never import `internal/adapter/platform/darwin`. `depguard` and `internal/architecture/dependency_boundary_test.go` enforce it. Details and platform file slots: `internal/adapter/platform/AGENTS.md`.
- **Coordinates**: all shared code uses global top-left origin, Y down, unscaled pixels. Cocoa's bottom-left flip stays inside the darwin adapter and never reaches shared Go. Details, including where a flip does *not* live: `docs/contributing/architecture.md` (Coordinate System).
- **Errors**: use `derrors` (`derrors.New` / `derrors.Wrap`). Unsupported platform behavior returns `derrors.CodeNotSupported` explicitly, never a silent no-op. Callers degrade via `IsNotSupported`.
- **`modes.Handler` has a strict locking contract.** Read `internal/app/modes/AGENTS.md` before touching modes or anything that calls back into the handler.

Runtime shape: a daemon plus a thin CLI. `neru launch` starts the daemon. Other commands dial a per-user Unix socket (`$XDG_RUNTIME_DIR/neru/neru.sock`, else `$TMPDIR/neru-<uid>/neru.sock`, 0600 in a 0700 directory) or a per-user Windows named pipe (`\\.\pipe\neru-<SID>`).

Endpoint lookup is in `internal/ipcendpoint`, the server in `internal/adapter/ipc`, handlers in `internal/app/ipcctrl`, and the public Go client in `client`. The endpoint stays scoped to one user and never widens. `docs/contributing/architecture.md` (Runtime Shape) has the detail.

New user-facing behavior usually needs a CLI command, an IPC handler, and the service/mode work behind it (the `neru-add-cli-command` skill walks through it). Startup is a numbered sequence of phases in `internal/app/new.go`, each unwound separately.

Input flow, in order: native event tap, `adapter/eventtap`, `app/modes/handler.go`, the active `Mode`, `app/services/*`, an adapter, the native API. Keys that steer the held-key glide leave that path at the handler (and at the hotkey binder). `app/heldmotion` integrates the held set on its own tick and posts to the system port directly.

Configuration is hot-reloadable TOML. Adding an option touches five links every time, and up to four more when it needs them. A guardrail test covers most of them. Read `internal/config/AGENTS.md` or use the `neru-add-config-option` skill.

One of the five is the option's **platform column**. Every option, mode flag and action declares on which of macOS, Linux and Windows writing it does anything. The declaration sits beside the vocabulary that owns it. Writing an inert one warns at load and is not refused (`docs/adr/0013-parity-is-measured-in-words-not-subsystems.md`).

## Conventions

`just fmt` and `just lint` enforce formatting and lint mechanics, so run them instead of memorizing rules. What tooling cannot enforce:

- Logging:
  - Give your subsystem's logger its own name (`logger.Named("eventtap")`). This is the direction, not an invariant. A package handed a logger that doesn't name it logs under its caller's name, and most do.
  - Constructors accept nil (`zap.NewNop()` fallback).
  - Use `error` only when an operation failed with no fallback and nothing upstream reports it, since every error prints a stack trace. Use `warn` when Neru degraded or fell back and kept running. Use `info` for lifecycle, config, and mode activation and exit only. Everything per-event or per-keypress goes to `debug`.
  - Log an error once, where it is handled. A function that returns an error does not also log it.
  - Messages are sentence case with no trailing period or decoration. Values go in snake_case fields and are never interpolated into the message.
  - **Never log UI text, element titles/values, hint search terms, keystreams, exec output, or raw config subtrees.** Log counts, durations, IDs and booleans instead.
- Tests: unit tests use port mocks from `internal/ports/mocks`. Real-OS tests are `*_integration_<os>_test.go` tagged `//go:build integration && <os>`. Tests are table-driven. Name the subject, `Test<Type>_<Method>` for a method or the function or guardrail otherwise (`TestSelectFrame`), and put the case in the table entry or `t.Run` name, which a failure already prints. Keep top-level names short. A guide file may claim a test exists only by naming it, and `internal/architecture/guide_test_citations_test.go` fails when a name one cites resolves to nothing. Platform stubs return `derrors.CodeNotSupported`. Contract tests pin that per subsystem rather than for every stub in the tree, and `internal/adapter/platform/AGENTS.md` names the ones that exist. Full user journeys (hotkey, then overlay draw, then cursor or click) run as plain unit tests through the simulation harness in `internal/app/simulation_harness_test.go`. Extend those journeys when changing user-visible mode behavior.
- Comments say what in a line or two, and fragments are fine. No semicolons or dashes joining clauses. History, rejected alternatives and incident write-ups go in the commit message or an ADR, with a one-line pointer in the code.
- Commits are conventional commits, and so is the PR title. Only the **title** reaches users. The repo squash-merges, so Release Please ships the title verbatim in the changelog and nothing from the branch (the `neru-create-pr` skill covers this).
- Each documented fact has exactly one home, listed in the ownership table in `docs/contributing/porting.md`. Capability *status* goes there, never in `docs/contributing/architecture.md` (shape, not status). Update docs in the same change as platform work.

## Agent Resources

- `.agents/skills/` is the canonical home for project skills. `.claude/skills` is a directory symlink to it, so never add skill bodies there. Each skill may carry an `agents/openai.yaml` overlay for Codex.
- `neru-add-config-option`, `neru-add-cli-command`, `neru-add-platform-feature`, `neru-create-pr` and `neru-file-issue` are for contributors. `neru-ask`, `neru-setup-config` and `neru-build-integration` are for users. They must work without a checkout, since every install method ships only the binary and man pages.
- `.claude/agents/` contains review profiles (`platform-boundary-reviewer`, `deadlock-reviewer`) that read the current contract from these guide files.
- `.claude/settings.json` wires a non-blocking format-on-edit hook.
- `internal/architecture/agent_contract_test.go` checks the layout. Every `AGENTS.md` (root and nested) keeps a sibling `CLAUDE.md` symlink, and `.claude/skills` stays a symlink to `.agents/skills`.

## Documentation

`docs/README.md` indexes everything. User docs live in `docs/guide/` (tutorials and how-to), `docs/concepts/` (explanation) and `docs/reference/` (lookup). Contributor docs live in `docs/contributing/`. The table of which doc owns which fact is in `docs/contributing/porting.md` (Documentation Checklist).

Contributors should start with `docs/contributing/architecture.md` (shape) and `docs/contributing/development.md` (workflow), and `docs/reference/platform-support.md` for capability status. Docs drift in places. When they disagree with code, read the code.

Keep this file lean, since it loads into every agent session. Add only contracts an agent cannot infer from the code. Area-specific depth goes in the nested guides, workflow depth in a skill.
