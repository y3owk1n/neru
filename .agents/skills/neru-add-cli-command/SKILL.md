---
name: neru-add-cli-command
description: "Add a Neru CLI command or flag: cobra command in internal/cli, IPC handler in internal/app/ipcctrl, service/mode work behind it, man pages, and docs/reference/cli.md. Use when adding or changing user-facing commands, subcommands, or flags. Not for config.toml options."
---

# Adding a CLI command to Neru

Neru is a daemon plus a thin CLI. Almost every command sends an IPC request
to the running daemon over its per-user Unix socket or Windows named pipe.
A new command touches three layers plus docs. Do not skip the IPC layer and
call app code from `internal/cli`, even when it compiles.

## The chain

1. **Cobra command** in `internal/cli/<name>.go`, registered in an `init()`
   like its siblings. Mode-shaped commands (hints/grid/scroll variants) use
   `BuildModeCommand(ModeConfig{...})` in `command_builders.go` instead of
   hand-written cobra. Look at `hints.go` first. Long help text follows the
   house style: prose, then flag explanations, then an `Examples:` block.
2. **IPC transport** is already generic (`internal/adapter/ipc`), so you only
   add an action string. Keep the wire shape in one place and reuse the
   request helpers in `internal/cli/cliutil`.
3. **IPC handler** in `internal/app/ipcctrl`. Write it as a `Controller`
   method in the file for its family (`lifecycle.go`, `modes.go`,
   `actions*.go`, `info*.go`, …) and add one entry to the table in
   `registerHandlers`. Build replies with `succeed`, `refuseAction`,
   `failAction` or `failWith`.
4. **The actual work** goes in `internal/app/services/*` or a mode, never in
   the handler. Handlers parse, delegate, and build the `ipc.Response`.
5. **Man pages**: regenerate with `just genman` (backed by `./cmd/genman`).
   The man pages come from cobra metadata. If one reads wrong, fix the
   command's `Short`/`Long`, not the output.
6. **Docs**: update `docs/reference/cli.md`. It is the one home for CLI
   reference facts.
7. **IPC reference**: a new IPC command gets a row in the Commands table of
   `docs/reference/ipc.md`. `internal/architecture/ipc_reference_test.go`
   fails while the table and the daemon's commands differ.
8. **Schemas**: when a reply type changes, run `just genschema`.
   `internal/architecture/ipc_schema_test.go` fails while
   `schemas/ipc.schema.json` is out of date.

## Mode flags are different

A flag on a mode command (`hints --action left_click`) is not registered by
hand. It is one entry in the descriptor table in `internal/domain/modecmd`.
The entry holds the flag's parser, its renderer, and the modes that accept
it. The command line, the daemon, the config validator and the reference all
read the flag from that entry.

After you add, remove or reword one, run `just genflagref` to rewrite the
generated region of `docs/reference/cli.md`.
`internal/architecture/mode_flag_contract_test.go` fails in three cases: a
descriptor is unregistered, a descriptor is missing from that region, or a
mode command offers a flag the table does not declare.

## Tests

- Command wiring and flag parsing: follow the table-driven patterns in
  `internal/cli/cli_test.go` / `*_internal_test.go`.
- Handler behavior: `internal/app/ipcctrl/*_test.go` with port mocks from
  `internal/ports/mocks`. Assert the response shape and that the right
  service call happened. Don't assert internals.
- Anything platform-gated must degrade with `derrors.CodeNotSupported`, and a
  contract test checks that (root `AGENTS.md`, "Hard rules").

## Verify

```bash
just build
./bin/neru <command> --help     # against a running daemon: ./bin/neru launch
just genman
```

Then run the standard pre-commit gate from AGENTS.md.
