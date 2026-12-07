---
name: neru-add-platform-feature
description: "Implement or stub Neru functionality for a specific OS/backend: port contract, build-tagged file slots, factory wiring, CodeNotSupported stubs, capability matrix, contract tests, and the docs ownership table. Use for any change under internal/adapter/platform or any *_darwin/_linux/_windows file. Not for pure-Go domain logic."
---

# Platform work in Neru

Platform code has Neru's strictest guardrails, and agents guess here most
often. A good change goes in an existing file slot and crosses the boundary
through a port. It returns `CodeNotSupported` wherever it is unimplemented,
and the capability matrix reports it honestly.

## Before writing code

1. Read `internal/adapter/platform/AGENTS.md`. It is the one home for the
   rules this skill follows: the One Rule, file slots, the factory and Linux's
   runtime compositor axis, loud stubs, capability honesty, coordinates, and
   generated Wayland bindings. Also read the `darwin/` or `linux/` guide for
   the native boundary you touch.
2. Read `internal/adapter/platform/profile.go`. It is the source of truth for
   each subsystem's backend family, primary-modifier expectations, and whether
   a backend needs CGO. CGO is decided **per backend**, not per OS.
3. Read the port you're implementing in `internal/ports/`. If the capability
   has no port yet, define the interface there first and add a mock in
   `internal/ports/mocks`.

## Tests

- Unit tests with port mocks stay platform-neutral.
- Real-OS behavior goes in `*_integration_<os>_test.go` tagged
  `//go:build integration && <os>`.
- Contract tests check `CodeNotSupported` per subsystem, not per stub. Update
  the subsystem's existing one if there is one. Write a new one when a caller
  could read the stub's `nil` as success, so that a later "implementation"
  that silently does nothing fails a test.
  `internal/adapter/platform/AGENTS.md` names the ones that exist.

## Docs (same change, not a follow-up)

`docs/contributing/porting.md` has the ownership table ("Documentation
Checklist"), and each fact has exactly one home. Capability status goes in
`docs/reference/platform-support.md`. The API or protocol behind it goes in
`docs/contributing/platform-internals.md`. Neither goes in
`docs/contributing/architecture.md` (shape only).
Linux setup details go in `docs/guide/linux.md` / `docs/guide/linux-desktops.md`.

## Verify

```bash
just lint                      # depguard enforces the One Rule
go test ./internal/architecture/
just test-foundation
```

Cross-compile the platforms you touched (`just build-linux`,
`just build-windows`) even when you can't run them. Build tags hide breakage
from a darwin-only `just build`. Then run the standard pre-commit gate. If you
can't run integration tests on the target OS, ask a maintainer to.
