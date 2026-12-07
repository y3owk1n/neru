# Copilot instructions

The full project contract for all agents is in [AGENTS.md](../AGENTS.md) at the
repository root. Newer Copilot versions read it natively. Follow it, in
particular:

- the One Rule (non-darwin code never imports `internal/adapter/platform/darwin`)
- the coordinate convention (global top-left origin, Y down)
- `derrors.CodeNotSupported` for platform stubs
- the `just fmt && just lint && just test && just build` pre-commit gate
