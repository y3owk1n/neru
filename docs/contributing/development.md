# Development guide

Set up, build, test and debug Neru, and decide where new code goes. The
contribution process is in [CONTRIBUTING.md](../../CONTRIBUTING.md) and code
conventions are in the root [AGENTS.md](../../AGENTS.md).

## Quick start

```bash
git clone https://github.com/y3owk1n/neru.git
cd neru
oku sync && oku allow   # or: brew install go just golangci-lint llvm
just build
./bin/neru launch       # runs in the foreground
./bin/neru hints        # from a second terminal, should show hint overlays
```

> [!IMPORTANT]
> On macOS the app that starts the daemon needs Accessibility permission. When
> you run `./bin/neru launch` by hand, that app is your terminal. Without it the
> smoke test reports an accessibility error and draws no overlays.

There is no `just run` recipe. The daemon and the CLI are the same
`./bin/neru` binary. On Linux, install the
[build dependencies](#build-dependencies) before your first build. To install
Neru for use, see [installation](../guide/installation.md).

## Development setup

### Prerequisites

- **Go 1.27+**, **Just** and **golangci-lint**, from oku or by hand (below)
- **Xcode Command Line Tools** (macOS): `xcode-select --install`
- **Build dependencies** (Linux): see [Build dependencies](#build-dependencies)
- **A POSIX shell and Bash** (Windows): `just` runs recipes with `sh` by
  default, and several call `bash` directly. Run them from Git Bash, which
  comes with Git for Windows, or another shell with both `sh` and `bash` on
  `PATH`. CI runs them under bash.
- An EditorConfig plugin, for the `.editorconfig` rules CI enforces

### Option A: oku (recommended)

[oku](https://github.com/y3owk1n/oku) installs the tools `oku.toml` lists, at
the versions in `oku.lock`, into a profile for this repo:

```bash
curl -fsSL https://raw.githubusercontent.com/y3owk1n/oku/main/install.sh | sh
oku sync               # install the toolchain
oku allow              # let the shell hook put it on PATH inside this repo
```

The installer's shell hook activates the profile when you `cd` in, or put
`eval "$(oku env --shell bash)"` in a [direnv](https://direnv.net/) `.envrc`.
CI installs the same versions from `oku.lock`. `oku update` moves each tool to
the newest version `oku.toml` allows, and `oku outdated` shows what is behind.

### Option B: manual installation

```bash
brew install go just golangci-lint llvm   # llvm supplies clang-format
```

Use the golangci-lint version in `oku.lock`, which CI uses. gopls, gofumpt
and golines are optional, through `go install`.

## Common tasks

`just --list` shows all recipes, including the Wayland protocol and icon ones.

| Command | Description |
| ------- | ----------- |
| `just build` | Compile for the current platform |
| `just build-darwin`, `build-linux [ARCH]`, `build-windows [ARCH]` | Build for one OS. `ARCH` defaults to amd64 |
| `just build-version v1.0.0` | Build with an explicit version string |
| `just release` | Optimized, stripped release build |
| `just dist` | Assemble the release layout (bin, man, `Neru.app`) in `build/dist` |
| `just install [-y]` | Build, `dist`, then run the release installer, `-y` auto-accepts |
| `just test` | Unit + integration, desktop-safe |
| `just test-unit`, `test-integration` | One tier only, desktop-safe |
| `just test-desktop` | Integration including the tests that drive the real cursor, keyboard and overlays |
| `just test-foundation` | Fast cross-platform-safe slice, CI runs it too |
| `just test-race`, `test-race-unit`, `test-race-integration` | The same tiers with `-race` |
| `just test-all` | `test` and `test-race`, desktop tests included, the deepest local check |
| `just test-ci` | What CI gates on: foundation, unit, race-unit, short integration |
| `just test-linux` | Run the Linux test suite in a CI-equivalent container (Docker) |
| `just test-nocgo` | Run the tests with CGO off on a Linux host, which builds the no-cgo backends. `test-linux-nocgo` runs the same tests in Docker |
| `just coverage`, `coverage-html` | Unit coverage as a total, or as a browsable `coverage.html` |
| `just loc` | Line counts by layer and platform, split into code, comments and tests, then the docs |
| `just lint` | golangci-lint, plus clang-tidy on `.m` files (macOS) |
| `just vet`, `vuln` | `go vet`, and `govulncheck` for reachable CVEs in dependencies |
| `just check-cross` | CGO-off type-check of the Linux and Windows builds |
| `just lint-cross` | Lint the Linux build with CGO on and the Windows build with CGO off, in Docker |
| `just ci` | The pre-push gate: the checks CI gates on, on this host |
| `just fmt`, `fmt-check` | Format Go and Objective-C, or check Objective-C formatting |
| `just genman` | Generate man pages |
| `just genflagref` | Rewrite the mode-flag reference in `docs/reference/cli.md` |
| `just gensupportref` | Rewrite the platform-support table in `docs/reference/platform-support.md` |
| `just genhookref` | Rewrite the hooks and hook-variable tables in `docs/reference/configuration.md` from the event catalog |
| `just genschema` | Rewrite `schemas/config.schema.json` and `schemas/ipc.schema.json` through `cmd/genschema` |
| `just clean` | Remove build artifacts |

Targeting a single package or test:

```bash
go test ./internal/domain/hint/
go test -run TestScrollMode_HandleKey_DoesNothing ./internal/app/modes/
go test -tags=integration ./internal/adapter/accessibility/
```

### What `just ci` covers, and what it does not

`just ci` runs `fmt-check lint vet build check-cross test-ci vuln`, in that
order, on this host. CI runs the same checks natively on macOS, Linux and
Windows, in two jobs per OS. `static` runs `lint`, `vet`, `build` and `vuln`,
plus `fmt-check` on macOS. `test` runs `test-ci`. So a green local run
covers one leg of three.

The Linux test leg also runs `test-nocgo`. `coverage` runs on macOS for pushes
to `main` only. The two
[Linux desktop legs](#what-the-linux-desktop-legs-cover-and-what-they-do-not)
run on Ubuntu. CI does not run `check-cross`. For the deepest local check on a
real desktop session, also run `just test-all`.

| Check | Covers | Misses |
| ----- | ------ | ------ |
| `just lint`, `just vet` | the host build | every other GOOS |
| `just check-cross` (in `just ci`, no Docker) | plain `//go:build linux` and `//go:build windows` files, CGO off | cgo-tagged files |
| `just lint-cross`, `just test-linux` (Docker) | the cgo Linux paths | left out of `just ci` so it runs without Docker ([ADR 0012](../adr/0012-the-first-hour-must-not-lie.md)). No workflow calls them. They are local stand-ins for CI's native Linux leg |

### What the Linux desktop legs cover, and what they do not

Two CI jobs run `just test-desktop` in a disposable Linux session
with D-Bus and AT-SPI. (On a local machine it takes over the desktop.) Both
need `CGO_ENABLED=1` and a responding accessibility bus. Both check their
session before any test runs. A failure reds the run, but the ruleset does not
require these jobs, so it does not block a merge.

| Job | Session | Required | Bar under [ADR 0013](../adr/0013-parity-is-measured-in-words-not-subsystems.md) |
| --- | ------- | -------- | --- |
| `desktop (ubuntu-latest)` | sway on the wlroots headless backend, Xwayland off | `zwlr_layer_shell_v1`, `zwlr_virtual_pointer_manager_v1` | behavioral parity (the blessed stack) |
| `desktop-x11 (ubuntu-latest)` | Xvfb with openbox, for `_NET_ACTIVE_WINDOW` | XTEST, XFIXES, RANDR, an EWMH window manager | capability parity |

The X11 leg exercises XTest, `XGrabKey`, `XGrabKeyboard`, XRandR,
`XGetImage`, the XFixes overlay shape, `_NET_ACTIVE_WINDOW` and `WM_CLASS`
identity, and `Xft.dpi` scaling. Both legs run with nothing focused. This is
the only place CI covers that state for the capability contract tests in
`internal/adapter/platform`. A leg fails if nothing executed, or if a test
skipped because it could not see the display server.

Neither leg covers:

- **Most desktop-driving tests**, which are macOS tests. The Linux ones are
  the smooth-scroll measurement, the X11 keyboard-grab and layout tests, and
  `neru services`, which also needs a systemd user manager.
- **KDE**, **a focused window**, and **behavioral parity on X11**.
- **Device access.** No `/dev/dri` and no `input` group, so the evdev and
  uinput paths cannot run.

## Building

### Without Just

```bash
VERSION=$(git describe --tags --always --dirty)
go build -trimpath -o bin/neru \
  -ldflags="-s -w -X github.com/y3owk1n/neru/internal/buildinfo.Version=$VERSION" ./cmd/neru
```

### Cross-platform checks

Before or during Linux or Windows work, run `just build && just test-foundation`.
`just test-foundation` runs the packages whose behavior is the same on all
three platforms. A failure there is a real cross-platform regression.
`just test` is complete only on the target OS, because integration tests are
tagged per OS.

- `just build-windows` cross-compiles from any host, with CGO off.
- `just build-linux` refuses unless the C compiler targets Linux, because Linux
  needs CGO. From macOS, use `just check-cross` or `just lint-cross`. CI builds
  tagged Linux release binaries on a native runner.
- `just build-linux arm64` on another architecture needs an arm64 C compiler
  as `CC`. Check the result with `file bin/neru`.
- `just lint` sees only the host platform. Reproduce Linux findings with
  `CGO_ENABLED=0 GOOS=linux golangci-lint run ./internal/...` and ignore the
  `unused` and `unparam` reports caused by the excluded `*_cgo.go` files.

CGO and modifier expectations depend on the backend, not the OS. Start from
[profile.go](../../internal/adapter/platform/profile.go) and
[CGO guidance](porting.md#cgo-guidance).

## Building on Linux

### Build dependencies

A Linux build uses CGO and links against distribution libraries that oku does
not provide. `just linux-deps` installs them, with a C compiler and pkg-config,
through apt, dnf or pacman.

- On Fedora 42 and later, also install `liboeffis-devel`. It ships
  separately there, and the recipe does not list it.
- On another distribution, install the equivalents of: cairo, wayland and
  wayland-protocols, libX11, libXtst, libXrandr, libXrender, libXext,
  libXfixes, libxkbcommon, libei and liboeffis, fontconfig, tesseract with
  English data, pipewire, and the DejaVu fonts.

The build links libei and liboeffis even if you only test on wlroots. DejaVu
is the default font when `font_family` is unset. What each library does at
run time is in the [Linux setup guide](../guide/linux.md).

## Testing

| Layer | What it checks | File pattern, tag | Command |
| ----- | -------------- | ----------------- | ------- |
| Unit | shared Go logic, using mocks from `internal/ports/mocks` | `*_test.go`, none | `just test-unit` |
| Contract | ports and adapters agree on error semantics such as `CodeNotSupported` | `*_test.go`, an OS tag where needed | `just test-unit` |
| Integration | real OS behavior | `*_integration_<os>_test.go`, `integration && <os>` | `just test-integration` |
| Architecture | the guardrails in `internal/architecture/`, from package boundaries to generated docs, indexed in [doc.go](../../internal/architecture/doc.go) | `*_test.go`, none | `just test-unit` |

When you stub a platform feature, update the subsystem's contract test, or
write one if a caller could read the stub's `nil` as success
([platform/AGENTS.md](../../internal/adapter/platform/AGENTS.md) names them).
Test naming and mocks are in the root [AGENTS.md](../../AGENTS.md), and the
macOS main-run-loop harness in
[darwin/AGENTS.md](../../internal/adapter/platform/darwin/AGENTS.md).

Integration tests are mostly macOS. Linux has a few in
`internal/adapter/platform/linux/` plus the evdev probe, smooth-scroll and
`neru services` tests. Windows has services, the overlay transition and the
UIA tree walk.

From a macOS host, run the Linux ones in the container. The `neru-linux-ci`
image exists only after `just test-linux` or `just lint-cross` has built it,
so run one of those first:

```bash
docker run --rm -v "$PWD":/src -w /src -e CGO_ENABLED=1 neru-linux-ci \
  go test -tags=integration ./...
```

CI runs them on `ubuntu-latest` through `just test-ci`, and on the
[Linux desktop legs](#what-the-linux-desktop-legs-cover-and-what-they-do-not).

### Running integration tests

- **`just test` and `just test-integration` are desktop-safe.** Tests that
  would drive the real cursor, keyboard or overlays skip themselves.
- **`just test-desktop` and `just test-all` include them.** They set
  `NERU_DESKTOP_TESTS=1` and take over the cursor and keyboard while they run.
  On macOS your terminal needs Accessibility permission.
- **Quit any running `neru` daemon first.** A live daemon holds the IPC socket,
  which makes the IPC integration tests skip.
- The recipes run with `-p 1` because the tests share one input device,
  daemon sockets and log files. They run with `-count=1` because Go's test
  cache cannot see whether Accessibility was granted or a daemon held the
  socket.

## Debugging

File logging is off by default. To turn it on, see
[Log file locations](../guide/troubleshooting.md#log-file-locations). For a step
debugger, run `dlv debug ./cmd/neru`.

### Timing a key

With `log_level = "debug"`, Neru logs how long each key pressed in a mode took,
split into segments. Releases and modifier presses are not timed. These are
only measurements. Nothing fails on them.

On macOS the clock is the key event's timestamp. The first segment is the
time the key waited before Neru's tap saw it, and the last ends at the frame.

- `Key timed` is a key pressed in a mode. `tap_wait` is the wait for the tap,
  `to_go` the call into Go, `handle` the dispatcher queue plus the mode's
  handling, and `render` the time to the frame the key asked for. `drew=false`
  means the key asked for no frame.
- `Hotkey timed` is an activation, from the hotkey press to the first frame
  with content after the overlay window came up. `to_overlay` covers the
  activation itself, including any accessibility walk.

A frame counts as done when its Core Animation transaction is committed. The
display shows it a little after that. Two keys that share one frame report the
later key. With timing off, the cost is a few atomic reads per key and per
frame.

On Linux and Windows the clock starts when the tap reads the key, and
activations are not timed. `Key timed` has `queue`, the wait in the
dispatcher queue. It also has `handle`, which covers the queue plus the mode's
handling, as `handle` does on macOS. On Linux the overlay paints inside that handling, so
`handle` includes the paint. On Windows the handling ends when the frame is
passed to the overlay thread, so the paint is not counted.

Windows reads the performance counter, because Go's clock there moves in
steps of 0.34 ms or more. With timing off, a key costs a nil check and two
zero checks.

## Adding code

### Where things go

| Directory                  | Role                                               |
| -------------------------- | -------------------------------------------------- |
| `internal/domain/`         | Pure business logic, entities, value objects       |
| `internal/ports/`          | Interface contracts (Accessibility, Overlay, Font) |
| `internal/adapter/`        | Platform-specific adapter implementations          |
| `internal/app/`            | Application orchestration, services, modes         |
| `internal/app/components/` | Mode-specific overlay rendering                    |
| `internal/app/modes/`      | Navigation mode implementations                    |
| `internal/cli/`            | Cobra CLI commands, IPC dispatch                   |
| `internal/config/`         | TOML parsing, validation, defaults                 |
| `internal/configschema/`   | Renders the `config.toml` JSON Schema from the config structs |
| `internal/ipcschema/`      | Renders the IPC JSON Schema from the wire types    |
| `internal/schematest/`     | Checks a document against a published schema, for tests |
| `internal/ipcendpoint/`    | Finds, binds and dials the per-user IPC endpoint   |
| `internal/derrors/`        | The shared error vocabulary                        |
| `internal/flagref/`        | Renders the mode-flag reference from the `modecmd` descriptor table |
| `internal/supportref/`     | Renders the platform-support table from the platform declarations |
| `internal/docsregion/`     | Finds and replaces a generated region in a docs page |
| `internal/architecture/`   | Guardrail tests, indexed in [doc.go](../../internal/architecture/doc.go) |
| `client/`                  | The public Go client for the IPC protocol          |
| `cmd/`                     | `neru`, plus the `genman`, `genflagref`, `gensupportref` and `genschema` generators |
| `schemas/`                 | The published JSON Schemas, written by `just genschema` |

What `client/` may import is in [Runtime shape](architecture.md#runtime-shape).
Layer boundaries are in
[Component architecture](architecture.md#component-architecture), and platform
file names in [File Layout Rules](porting.md#file-layout-rules).

**Configuration options**: follow [config/AGENTS.md](../../internal/config/AGENTS.md)
or the `neru-add-config-option` skill.

**Actions**:

1. Define the action in `internal/domain/action/action.go`
2. Implement it in `internal/app/services/action_service.go`
3. Wire pending-action dispatch in `internal/app/modes/mode_handlers.go` (the
   per-mode files set it via `Context.SetPendingAction`)
4. Update config and documentation

**UI components**:

1. Create the component in `internal/app/components/`
2. Implement drawing in `internal/adapter/overlay/render/`
3. Put macOS Objective-C in `internal/adapter/platform/darwin/` behind
   `//go:build darwin`, with a no-op stub elsewhere
4. Build the render overlay in `internal/adapter/overlay/manager/components.go`
   and the app-side component in `internal/app/component_factory.go`

**CLI commands**: a cobra command in `internal/cli/` (registered in an
`init()`), the IPC handler in `internal/app/ipcctrl/`, `just genman`, and the
[CLI reference](../reference/cli.md). A new IPC command also needs a row in
the Commands table of the [IPC protocol](../reference/ipc.md#commands), which
[ipc_reference_test.go](../../internal/architecture/ipc_reference_test.go)
checks. When a reply type changes, run `just genschema`, or
[ipc_schema_test.go](../../internal/architecture/ipc_schema_test.go) fails.
The `neru-add-cli-command` skill covers these steps.

**Mode flags**: add one entry to the descriptor table in
`internal/domain/modecmd`, then run `just genflagref`. The entry registers the
flag on each command that accepts it and writes its
[CLI reference](../reference/cli.md) row. Declare its platforms in
`platform_support.go` beside the table, as config options and actions do in
their packages, then run `just gensupportref`.

[mode_flag_contract_test.go](../../internal/architecture/mode_flag_contract_test.go)
fails while the reference is out of date with the descriptor entry.
[platform_support_test.go](../../internal/architecture/platform_support_test.go)
fails while the flag has no platform declaration. At load, the daemon warns
once about inert words a configuration uses.

### Dependency injection

Constructors take their dependencies. `internal/app/new.go` assembles them
in numbered phases that unwind in reverse on failure. `app.New` takes
functional options ([options.go](../../internal/app/options.go)), which tests
use to substitute doubles: `WithSystemPort`, `WithAccessibility`,
`WithEventTap`, `WithIPCServer`, `WithOverlayPort`, `WithHotkeyService`,
`WithWatcher`, `WithConfig`, `WithConfigPath`, `WithLogger`,
`WithWrittenConfig` and `WithConfigWarnings`. An option left out falls back to
the real adapter.

### Mode interface contract

Each navigation mode implements `Mode` (`Activate(modecmd.Activation)`,
`HandleKey(string)`, `Exit()`,
`RefreshForMonitorMove(context.Context, image.Rectangle)`) from
[handler.go](../../internal/app/modes/handler.go). A flag that varies
activation is a [modecmd](../../internal/domain/modecmd) descriptor plus an
`Activation` field, not a new method. The shape of a new mode and its locking
contract are in [modes/AGENTS.md](../../internal/app/modes/AGENTS.md).

## Docs site

The site in [website/](../../website/) renders the user docs in `docs/guide/`,
`docs/concepts/`, `docs/reference/` and `docs/project/` with Astro Starlight.
It reads them in place and copies nothing. Contributor docs stay on GitHub,
and site links to them go there.

Each page's first heading is its title. The sidebar follows the sections and
links in [docs/README.md](../README.md), so a new page needs a link there. The
site publishes two channels: the newest release tag's docs at the root, and
`main` under `nightly/`.

Node comes from [website/oku.toml](../../website/oku.toml). Run
`oku sync && oku allow` in `website/` once, then:

| Recipe                 | What it does                                          |
| ---------------------- | ----------------------------------------------------- |
| `just website-install` | Install the site's npm dependencies                   |
| `just website-dev`     | Serve this checkout's docs as nightly, with reloading. The latest channel is not built, so the version switcher is disabled |
| `just website-check`   | Type-check the site                                   |
| `just website-build`   | Build both channels into `website/dist/site`, then check every internal link |
| `just website-preview` | Serve the build as GitHub Pages does, 404 page included. Use this to try the version switcher and 404 redirects |

The website workflow builds the site on pull requests that touch `docs/`,
`website/` or the workflow file. It deploys to GitHub Pages on pushes to
`main` that touch the same paths, and on releases.

## Release process

Merging the [Release Please](https://github.com/googleapis/release-please) PR
publishes a semantic version and its binaries on GitHub, with a changelog built
from the [PR titles](../../CONTRIBUTING.md#commit-messages) on `main`. The
Homebrew bump happens in a separate repo.
