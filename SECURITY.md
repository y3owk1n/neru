# Security Policy

## Supported Versions

Only the **latest release** receives security fixes. We do not back-port patches to older versions.

| Version        | Supported          |
| -------------- | ------------------ |
| Latest release | ✅ Yes             |
| Older releases | ❌ No              |

---

## Reporting a Vulnerability

**Please do not open a public GitHub issue for security vulnerabilities.**

Instead, report them privately:

1. **GitHub Security Advisories (preferred).** Go to [Security → Report a vulnerability](https://github.com/y3owk1n/neru/security/advisories/new) on this repository. This creates a private advisory that only maintainers can see.
2. **Direct contact.** Reach out to [@y3owk1n](https://github.com/y3owk1n) via GitHub if you cannot use the advisory flow.

Please include:

- A description of the vulnerability and its potential impact.
- Steps to reproduce or a proof-of-concept.
- The version(s) affected.
- Any suggested fix, if you have one.

### What to Expect

- **Acknowledgment** within **48 hours** of your report.
- A fix or mitigation plan within **7 days** for confirmed vulnerabilities.
- Credit in the release notes (unless you prefer to remain anonymous).

---

## Security Model

This section describes what Neru can access, which defines what counts as a vulnerability.

### Permissions

Neru requires **macOS Accessibility permission** to function. This grants it the ability to:

- Read UI element metadata (labels, roles, bounds) via the Accessibility API.
- Simulate mouse actions (click, scroll, drag) at specific coordinates.
- Monitor global keyboard events via an event tap.
- Register global hotkeys.

These are powerful system permissions. Neru uses them **only** for keyboard-driven navigation and does **not** record, transmit, or log the content of UI elements or keystrokes beyond what is needed for its navigation modes.

### No Network Access

Neru does **not**:

- Make any outbound network connections.
- Send telemetry, analytics, or crash reports.
- Contact update servers or phone home.

All communication is local. The CLI and daemon talk over a **Unix domain socket** on macOS and Linux, and a **named pipe** on Windows.

### IPC

The CLI communicates with the running daemon over that endpoint using a JSON-based message protocol. It is never exposed over the network, and it is scoped to the user running the daemon. The socket is mode `0600` inside a `0700` directory that user owns, the named pipe carries that user's SID in its name and a security descriptor naming that SID alone, and on macOS and Linux the daemon also reads the connecting process's uid from the kernel and serves only its own. See [Architecture](docs/contributing/architecture.md#runtime-shape) for the exact locations.

### Who Can Drive Neru

The IPC endpoint refuses other users. It does not refuse other programs you run. Any process running as your user can send the daemon any command and use Neru's permissions through it. `neru query hints` returns the titles of the elements in the focused window, `neru run` runs `exec` steps, and the action commands click anywhere on screen. That process could also edit your `config.toml` and bind an `exec` action, so gating single commands would protect nothing. Your user account is the boundary. Run only programs you trust as your user, as with any tool that holds the Accessibility permission.

### CGo / Objective-C Bridge

Neru uses CGo to call macOS Objective-C APIs for accessibility, overlays, hotkeys, and event taps. The bridge code lives in `internal/adapter/platform/darwin/` and is the primary attack surface for memory-safety issues. If you find a vulnerability in this layer (buffer overflow, use-after-free, etc.), please report it.

### Dependencies

Neru has a small dependency footprint. Go modules are managed via `go.sum` for integrity verification. We recommend reviewing dependency updates carefully, especially those touching CGo or system API bindings.

---

## Scope

The following are **in scope** for security reports:

- Privilege escalation through the accessibility permission.
- IPC socket vulnerabilities (e.g. another user running commands through the daemon).
- Memory safety issues in the CGo/Objective-C bridge.
- Information disclosure (e.g. logging sensitive UI content).
- Dependency vulnerabilities with a realistic exploit path.

The following are **out of scope**:

- Issues that require the attacker to already have local root access.
- A process already running as your user that drives Neru through its IPC endpoint. See [Who Can Drive Neru](#who-can-drive-neru).
- Denial-of-service against the local daemon (the user can restart it).
- Vulnerabilities in macOS itself or its Accessibility API.
- Social engineering attacks.

---

Thank you for helping keep Neru and its users safe.
