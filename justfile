# Neru build system
# Version info (can be overridden)

VERSION := `git describe --tags --always --dirty 2>/dev/null || echo "dev"`
GIT_COMMIT := `git rev-parse --short HEAD 2>/dev/null || echo "unknown"`
BUILD_DATE := `date -u +"%Y-%m-%dT%H:%M:%SZ"`

# macOS deployment target (used in CGO CFLAGS and as an env var for clang/ld).
MACOSX_DEPLOYMENT_TARGET := "14.0"

# pipewire's libspa-0.2.pc adds -fno-strict-overflow on newer distros (Ubuntu
# 26.04) and cgo rejects pkg-config flags it doesn't know. Harmless elsewhere.
export CGO_CFLAGS_ALLOW := "-fno-strict-overflow"

# Ldflags for version injection. Windows builds for the console subsystem (no
# -H windowsgui) so one neru.exe is both CLI and daemon. The daemon frees the
# console it was started from (internal/cli/console_windows.go).

LDFLAGS := "-s -w -X github.com/y3owk1n/neru/internal/buildinfo.Version=" + VERSION + " -X github.com/y3owk1n/neru/internal/buildinfo.GitCommit=" + GIT_COMMIT + " -X github.com/y3owk1n/neru/internal/buildinfo.BuildDate=" + BUILD_DATE

# Default build
[doc('Build the development binary, which plain `just` with no recipe runs.')]
default: build

# Dev build. CGO on for macOS (Objective-C bridge) and Linux (X11/Wayland
# backends), off on Windows.
[doc('Build the development binary into bin/neru, CGO on except on Windows.')]
build:
    @echo "Building Neru..."
    @echo "Version: {{ VERSION }}"
    {{ if os() == "windows" { "CGO_ENABLED=0" } else { "CGO_ENABLED=1" } }} go build -ldflags="{{ LDFLAGS }}" -o bin/neru{{ if os() == "windows" { ".exe" } else { "" } }} ./cmd/neru
    @echo "✓ Build complete: bin/neru"

# Build a Linux binary. Needs a C compiler that targets linux/ARCH.
#
# CGO pulls in Go's cgo runtime, which a macOS clang can't build (assembler
# errors against the macOS SDK). So check what CC targets first and list the
# alternatives if it isn't Linux.
#
# Fails open: only amd64 and arm64 are checked, and a compiler that can't
# answer -dumpmachine is let through.
[doc('Build a Linux binary with CGO, using a Linux-targeting C compiler.')]
build-linux ARCH="amd64":
    #!/usr/bin/env bash
    set -euo pipefail
    # CC may include flags ("clang --target=...", "ccache gcc"), so leave it
    # unquoted on the -dumpmachine call.
    cc=${CC:-$(go env CC)}
    triple=$($cc -dumpmachine 2>/dev/null || true)
    case "{{ ARCH }}" in
        amd64) linux_triple='^(x86_64|amd64)-.*linux' ;;
        arm64) linux_triple='^(aarch64|arm64)-.*linux' ;;
        *) linux_triple='linux' ;;
    esac
    if [[ -n "$triple" ]] && ! echo "$triple" | grep -Eq "$linux_triple"; then
        echo "error: cannot build linux/{{ ARCH }} with CGO here — the C compiler ($cc) targets $triple." >&2
        echo "       Neru's Linux build needs CGO for the X11 and Wayland backends, so Go's own cgo" >&2
        echo "       runtime is compiled too, against the host SDK, and fails." >&2
        echo "" >&2
        echo "Supported alternatives:" >&2
        echo "  just lint-cross    compiles and lints the Linux build (amd64) with CGO on, in Docker" >&2
        echo "  just check-cross   fast type-check of the Linux and Windows builds, CGO off, no Docker" >&2
        echo "  CGO_ENABLED=0 GOOS=linux GOARCH={{ ARCH }} go build ./cmd/neru" >&2
        echo "                     pure-Go Linux binary; the CGO-only backends compile out, so it is" >&2
        echo "                     not the shipped product (docs/contributing/porting.md#cgo-guidance)" >&2
        echo "" >&2
        echo "Have a Linux cross toolchain? Re-run with CC=<linux-targeting-compiler>." >&2
        exit 1
    fi
    echo "Building Neru for linux/{{ ARCH }}..."
    mkdir -p bin
    CGO_ENABLED=1 GOOS=linux GOARCH={{ ARCH }} go build -ldflags="{{ LDFLAGS }}" -o bin/neru-linux-{{ ARCH }} ./cmd/neru
    echo "✓ Build complete: bin/neru-linux-{{ ARCH }}"

# Generate Windows resource files (.syso) for the app icon and manifest.
# Run before building for Windows. go build picks them up from cmd/neru/.
[doc('Generate the Windows icon and manifest .syso files into cmd/neru/.')]
generate-winres ARCH="amd64":
    #!/usr/bin/env bash
    set -euo pipefail
    cd cmd/neru
    echo "Generating Windows resources for {{ ARCH }}..."
    go run github.com/tc-hib/go-winres@v0.3.3 simply \
        --icon ../../assets/neru-appicon.png \
        --manifest gui \
        --arch {{ ARCH }} \
        --file-description "Neru keyboard-driven navigation tool" \
        --product-name "Neru" \
        --original-filename "neru.exe"
    echo "✓ Windows resources generated"

# Build a Windows binary from any host. Grid, recursive grid, scroll, global
# hotkeys, mouse injection, IPC and initial UIA accessibility.
[doc('Build a Windows binary from any host, with CGO off.')]
build-windows ARCH="amd64":
    @echo "Building Neru for windows/{{ ARCH }}..."
    mkdir -p bin
    just generate-winres {{ ARCH }}
    CGO_ENABLED=0 GOOS=windows GOARCH={{ ARCH }} go build -ldflags="{{ LDFLAGS }}" -o bin/neru-windows-{{ ARCH }}.exe ./cmd/neru
    @echo "✓ Build complete: bin/neru-windows-{{ ARCH }}.exe"

# Build a macOS binary for this host. Needs CGO for the native bridge.
[doc('Build a macOS binary for this host, native bridge included.')]
build-darwin:
    @echo "Building Neru for macOS..."
    mkdir -p bin
    CGO_ENABLED=1 go build -ldflags="{{ LDFLAGS }}" -o bin/neru-darwin ./cmd/neru
    @echo "✓ Build complete: bin/neru-darwin"

# Build with optimizations for release
[doc('Build an optimized, trimpath release binary into bin/neru.')]
release:
    @echo "Building release version..."
    @echo "Version: {{ VERSION }}"
    @echo "Commit: {{ GIT_COMMIT }}"
    @echo "Date: {{ BUILD_DATE }}"
    CGO_ENABLED=1 go build -ldflags="{{ LDFLAGS }}" -trimpath -o bin/neru ./cmd/neru
    @echo "✓ Release build complete: bin/neru"

# Build with custom version
[doc('Build a release binary stamped with the version you pass.')]
build-version VERSION_OVERRIDE:
    @echo "Building Neru with custom version..."
    CGO_ENABLED=1 go build -ldflags="-s -w -X github.com/y3owk1n/neru/internal/buildinfo.Version={{ VERSION_OVERRIDE }} -X github.com/y3owk1n/neru/internal/buildinfo.GitCommit={{ GIT_COMMIT }} -X github.com/y3owk1n/neru/internal/buildinfo.BuildDate={{ BUILD_DATE }}" -trimpath -o bin/neru ./cmd/neru
    @echo "✓ Build complete: bin/neru (version: {{ VERSION_OVERRIDE }})"

# Build a macOS release artifact for CI on a native macOS host.

# Usage: just release-ci-darwin arm64 v1.2.3
[doc('Build the macOS release artifact, on a native macOS host.')]
release-ci-darwin ARCH VERSION_OVERRIDE:
    @echo "Building release artifact (darwin/{{ ARCH }}) for CI..."
    @echo "Version: {{ VERSION_OVERRIDE }}"
    @echo "Commit: {{ GIT_COMMIT }}"
    @echo "Date: {{ BUILD_DATE }}"
    mkdir -p bin
    CGO_ENABLED=1 GOOS=darwin GOARCH={{ ARCH }} MACOSX_DEPLOYMENT_TARGET={{ MACOSX_DEPLOYMENT_TARGET }} CGO_LDFLAGS_ALLOW='-Wl,.*' CGO_LDFLAGS='-Wl,-macosx_version_min,{{ MACOSX_DEPLOYMENT_TARGET }}' go build -ldflags="-s -w -X github.com/y3owk1n/neru/internal/buildinfo.Version={{ VERSION_OVERRIDE }} -X github.com/y3owk1n/neru/internal/buildinfo.GitCommit={{ GIT_COMMIT }} -X github.com/y3owk1n/neru/internal/buildinfo.BuildDate={{ BUILD_DATE }}" -trimpath -o bin/neru-darwin-{{ ARCH }} ./cmd/neru
    @echo "✓ Release artifact for darwin/{{ ARCH }} built successfully"

# Build a Linux release artifact for CI on a native Linux host.

# Usage: just release-ci-linux amd64 v1.2.3
[doc('Build the Linux release artifact, on a native Linux host.')]
release-ci-linux ARCH VERSION_OVERRIDE:
    @echo "Building release artifact (linux/{{ ARCH }}) for CI..."
    @echo "Version: {{ VERSION_OVERRIDE }}"
    @echo "Commit: {{ GIT_COMMIT }}"
    @echo "Date: {{ BUILD_DATE }}"
    mkdir -p bin
    CGO_ENABLED=1 GOOS=linux GOARCH={{ ARCH }} go build -ldflags="-s -w -X github.com/y3owk1n/neru/internal/buildinfo.Version={{ VERSION_OVERRIDE }} -X github.com/y3owk1n/neru/internal/buildinfo.GitCommit={{ GIT_COMMIT }} -X github.com/y3owk1n/neru/internal/buildinfo.BuildDate={{ BUILD_DATE }}" -trimpath -o bin/neru-linux-{{ ARCH }} ./cmd/neru
    @echo "✓ Release artifact for linux/{{ ARCH }} built successfully"

# Build a Windows release artifact for CI.

# Usage: just release-ci-windows amd64 v1.2.3
[doc('Build the Windows release artifact, from any host.')]
release-ci-windows ARCH VERSION_OVERRIDE:
    @echo "Building release artifact (windows/{{ ARCH }}) for CI..."
    @echo "Version: {{ VERSION_OVERRIDE }}"
    @echo "Commit: {{ GIT_COMMIT }}"
    @echo "Date: {{ BUILD_DATE }}"
    mkdir -p bin
    just generate-winres {{ ARCH }}
    CGO_ENABLED=0 GOOS=windows GOARCH={{ ARCH }} go build -ldflags="-s -w -X github.com/y3owk1n/neru/internal/buildinfo.Version={{ VERSION_OVERRIDE }} -X github.com/y3owk1n/neru/internal/buildinfo.GitCommit={{ GIT_COMMIT }} -X github.com/y3owk1n/neru/internal/buildinfo.BuildDate={{ BUILD_DATE }}" -trimpath -o bin/neru-windows-{{ ARCH }}.exe ./cmd/neru
    @echo "✓ Release artifact for windows/{{ ARCH }} built successfully"

# Assemble the release layout: bin/neru, share/man/man1 and, on macOS, an
# ad-hoc signed Neru.app. Same tree a release zip unpacks to, used by the
# installer and CI. BIN defaults to `just build` output, CI passes its
# cross-built binary and the Info.plist versions. The bodies are in
# scripts/dist.sh and scripts/dist.ps1 (a shebang recipe would need cygpath on
# Windows).
# Usage: just dist [BIN] [OUT] [BUNDLE_VERSION] [SHORT_VERSION] [BUILD_ID]
[unix]
[doc('Assemble the release layout (bin, man, Neru.app on macOS) under build/dist.')]
dist BIN="" OUT="build/dist" BUNDLE_VERSION="" SHORT_VERSION="" BUILD_ID="":
    NERU_DIST_VERSION="{{ VERSION }}" bash scripts/dist.sh "{{ BIN }}" "{{ OUT }}" "{{ BUNDLE_VERSION }}" "{{ SHORT_VERSION }}" "{{ BUILD_ID }}"

[windows]
[doc('Assemble the release layout (bin, man) under build/dist.')]
dist BIN="" OUT="build/dist" BUNDLE_VERSION="" SHORT_VERSION="" BUILD_ID="":
    powershell -NoProfile -ExecutionPolicy Bypass -File scripts/dist.ps1 -Bin "{{ BIN }}" -Out "{{ OUT }}" -Version "{{ VERSION }}"

# Build, assemble and install with the release installer (scripts/install.sh,
# install.ps1 on Windows), so a source install goes where a release does.
# -y accepts all prompts. Other flags go to the installer.
[unix]
[doc('Build and install from source via the release installer; -y auto-accepts.')]
install *ARGS: build dist
    bash scripts/install.sh --from build/dist {{ ARGS }}

[windows]
[doc('Build and install from source via the release installer; -y auto-accepts.')]
install *ARGS: build dist
    powershell -NoProfile -ExecutionPolicy Bypass -File scripts/install.ps1 -From build/dist {{ ARGS }}

# Remove what `just install` or the curl installer put in place. -y accepts
# the prompts. --purge also removes config and logs (kept otherwise).
[unix]
[doc('Undo `just install`. Your config survives unless you pass --purge.')]
uninstall *ARGS:
    bash scripts/install.sh --uninstall {{ ARGS }}

[windows]
[doc('Undo `just install`. Your config survives unless you pass -Purge.')]
uninstall *ARGS:
    powershell -NoProfile -ExecutionPolicy Bypass -File scripts/install.ps1 -Uninstall {{ ARGS }}

# Run tests

# Unit + integration tests. Tests that drive the real cursor, keyboard or
# overlays skip here. `just test-desktop` includes them.
[doc('Run the unit and integration tests, leaving the desktop alone.')]
test: test-unit test-integration
    @echo "Running all tests..."

# Run unit tests
#
# No -v here, on test-race-unit, test-foundation or test-integration-ci. The
# other integration recipes keep it. Read ADR 0012
# (docs/adr/0012-the-first-hour-must-not-lie.md) before changing that.
# Without -v go test still prints failures in full, so the flag only adds
# passing lines. Where it stays, the runs are serialized, skip a lot headless
# and have hung, so per-test lines show progress.
[doc('Run the unit tests.')]
test-unit:
    @echo "Running unit tests..."
    go test ./...

# Run the packages with no platform-tagged source, so behavior is the same on
# macOS, Linux and Windows. A failure here is a cross-platform regression.
#
# The list is kept by hand. TestFoundationSliceRecipe (internal/architecture)
# fails when it drifts, and `just list-foundation-packages` prints the fixed
# list. CI runs this via test-ci.
[doc('Run the test slice whose behavior is identical on all three platforms.')]
test-foundation:
    @echo "Running cross-platform foundation tests..."
    go test ./internal/config ./internal/config/loader \
        ./internal/app/components \
        ./internal/app/heldmotion ./internal/app/heldrepeat \
        ./internal/app/ipcctrl \
        ./internal/app/keybinding \
        ./internal/app/modes \
        ./internal/app/sequence \
        ./internal/app/services ./internal/app/services/indicator \
        ./internal/app/services/modeindicator \
        ./internal/app/services/stickyindicator \
        ./internal/app/services/virtualpointer \
        ./internal/architecture ./internal/buildinfo ./internal/cli/cliutil \
        ./internal/domain ./internal/domain/action \
        ./internal/domain/element ./internal/domain/event \
        ./internal/domain/grid \
        ./internal/domain/hint ./internal/domain/keyvocab \
        ./internal/domain/modecmd ./internal/domain/motion \
        ./internal/domain/parity \
        ./internal/domain/recursivegrid ./internal/domain/screentext \
        ./internal/domain/bisect \
        ./internal/domain/state ./internal/derrors \
        ./internal/flagref ./internal/supportref ./internal/configschema \
        ./internal/describe ./internal/hookref \
        ./internal/schematest \
        ./client \
        ./internal/adapter/logger \
        ./internal/adapter/overlay/render/badge \
        ./internal/adapter/overlay/render/motion \
        ./internal/adapter/platform/compositorcli \
        ./internal/adapter/platform/configalert \
        ./internal/adapter/platform/cursoranim \
        ./internal/adapter/platform/fontcache \
        ./internal/adapter/platform/fontgeneric \
        ./internal/adapter/platform/modifierstate \
        ./internal/adapter/platform/mousestate \
        ./internal/adapter/platform/scrollanim \
        ./internal/adapter/systray/icon \
        ./internal/adapter/vision/contour \
        ./internal/adapter/vision/frame \
        ./internal/adapter/vision/segment \
        ./internal/ports \
        ./internal/domain/geometry
    @echo "✓ Cross-platform foundation tests passed"

# Print the packages test-foundation should run, to fix the recipe after
# TestFoundationSliceRecipe reports drift. The rule lives in that test only (a
# package qualifies when it builds the same files on darwin, linux and windows
# and has tests).
[doc('Print the package list the test-foundation recipe should be running.')]
list-foundation-packages:
    @NERU_LIST_FOUNDATION=1 go test -count=1 -v \
        -run TestFoundationSliceRecipe ./internal/architecture | grep '^\./'

# Run integration tests (desktop-safe subset)
# Tests that drive the cursor, keyboard or overlays check NERU_DESKTOP_TESTS
# (requireDesktop) and skip here. `just test-desktop` opts in.
#
# -p 1 runs one package binary at a time, since the tests share the input
# device, daemon sockets and log files.
#
# -count=1 turns off the test cache. The cache can't see what these tests
# depend on (Accessibility grant, socket owner, locked screen), so a cached
# pass may come from a run under other conditions.
[doc('Run the integration tests, minus the ones that drive the desktop.')]
test-integration:
    @echo "Running integration tests (desktop-safe)..."
    go test -tags=integration -p 1 -count=1 -v ./...

# Run the full integration suite, including tests that drive the desktop
# (cursor, clicks, scrolls, overlays, an event tap on the keyboard). Leave the
# machine alone while it runs. Needs Accessibility permission (System
# Settings, Privacy & Security).
[doc('Run every integration test, including the ones that drive the desktop.')]
test-desktop:
    @echo "Running integration tests (including desktop-driving tests)..."
    NERU_DESKTOP_TESTS=1 go test -tags=integration -p 1 -count=1 -v ./...

# Run with race detection
[doc('Run the unit and integration tests under the race detector.')]
test-race: test-race-unit test-race-integration
    @echo "Running tests with race detection..."

# Run unit tests with race detection
# No -v, see test-unit.
[doc('Run the unit tests under the race detector.')]
test-race-unit:
    @echo "Running unit tests with race detection..."
    go test -race ./...

# Run integration tests with race detection
# -p 1 and -count=1 as in test-integration.
[doc('Run the integration tests under the race detector.')]
test-race-integration:
    @echo "Running integration tests with race detection..."
    go test -tags=integration -race -p 1 -count=1 -v ./...

# Every suite, plain and under -race (unit, integration, race-unit,
# race-integration), desktop tests included. Needs a real desktop with
# Accessibility granted and takes over the cursor and keyboard. CI runs
# test-ci, which drops the passes that mean nothing headless.
[doc('Run every suite, plain and under -race, desktop-driving tests included.')]
test-all:
    NERU_DESKTOP_TESTS=1 just test test-race

# Integration tests as CI runs them. -short makes tests that need the real
# cursor, keyboard or OS permissions skip explicitly via testing.Short().
# GitHub runners have no Accessibility grant or interactive session.
# Permission-free tests (config, logger, IPC, CLI) still run.
[doc('Run the integration tests the way CI does, under -short.')]
test-integration-ci:
    @echo "Running integration tests (CI profile: -short)..."
    go test -tags=integration -short -p 1 -count=1 ./...

# What CI's test job runs: foundation, unit, unit -race and the CI integration
# profile. Integration under -race is left to test-all, since on a runner with
# no permissions it doubles the time of the weakest pass.
#
# test-foundation repeats packages test-unit runs. It is here to check the
# recipe itself (a stale list once broke it for weeks unnoticed, #1221 and
# #1267). TestFoundationSliceInCI keeps it here. CI runs this on all three
# platforms.
[doc('Run every test suite CI runs: foundation, unit, unit -race, integration.')]
test-ci: test-foundation test-unit test-race-unit test-integration-ci

# Run the checks CI gates a pull request on, in the same order, on this host.
# CI runs them on macOS, Linux and Windows, so this is one leg of three. This
# is the pre-push bar. `just test-all` adds the desktop and race passes.
#
# check-cross covers part of the other legs. go vet and golangci-lint follow
# the host's build tags, so a break in a linux- or windows-tagged file shows up
# nowhere else here. It runs after build so compile errors come first. Its
# limits are in docs/contributing/development.md.
#
# lint-cross and test-linux are left out because they need Docker (see
# docs/adr/0012-the-first-hour-must-not-lie.md). Run them on demand.
[doc('Run the checks CI gates a pull request on, on this host only.')]
ci: fmt-check lint vet build check-cross test-ci vuln
    @echo "✓ All CI checks passed"

# Check if files are formatted correctly
[doc('Check that the Objective-C sources are clang-format clean.')]
fmt-check:
    #!/usr/bin/env bash
    echo "Not checking formatting for go files... It will be checked in lint"
    echo "Checking Objective-C file formatting..."
    EXIT_CODE=0
    while IFS= read -r -d '' file; do
        case "$file" in *.c) af=file.c;; *) af=file.m;; esac
        OUTPUT=$(clang-format --dry-run -Werror --style=file --assume-filename="$af" "$file" 2>&1)
        RESULT=$?
        # Filter out the "does not support C++" warnings
        FILTERED=$(echo "$OUTPUT" | grep -v "Configuration file(s) do(es) not support C++")
        if [ -n "$FILTERED" ]; then
            echo "$FILTERED"
        fi
        if [ $RESULT -ne 0 ] && [ -n "$FILTERED" ]; then
            EXIT_CODE=1
        fi
    done < <(find internal/adapter \( -name "*.h" -o -name "*.m" -o -name "*.c" \) -print0)
    if [ $EXIT_CODE -ne 0 ]; then
        echo "Some Objective-C files are not properly formatted. Run 'just fmt' to fix them."
        exit 1
    fi
    echo "✓ All Objective-C files are properly formatted"

# Generate man pages
[doc('Generate the man pages into OUTPUT_DIR.')]
genman OUTPUT_DIR="build/man":
    @echo "Generating man pages..."
    go run -ldflags="-X github.com/y3owk1n/neru/internal/buildinfo.Version={{ VERSION }}" ./cmd/genman {{ OUTPUT_DIR }}
    @echo "✓ Man pages generated in {{ OUTPUT_DIR }}/"

# Rewrite the mode-flag reference from the grammar's descriptor table.
# Run after changing a mode flag. A guardrail test fails while it is stale.
[doc('Rewrite the mode-flag reference in docs/reference/cli.md from the grammar.')]
genflagref:
    @echo "Generating the mode-flag reference..."
    go run ./cmd/genflagref docs/reference/cli.md

# Rewrite the hooks and hook-variable tables from the event catalog. Run after
# adding an event or changing its variables. A guardrail test fails while the
# page is stale.
[doc('Rewrite the hooks tables in docs/reference/configuration.md.')]
genhookref:
    @echo "Generating the hooks reference..."
    go run ./cmd/genhookref docs/reference/configuration.md

# Rewrite the published schemas: config.toml's from the config structs, IPC's
# from the wire types. Run after changing either. Guardrail tests fail while a
# committed schema is stale.
[doc('Rewrite the schemas in schemas/ from the config structs and the IPC wire types.')]
genschema:
    @echo "Generating the schemas..."
    go run ./cmd/genschema .

# Rewrite the platform-support table from the per-vocabulary declarations.
# Run after changing a platform column in a platform_support.go. A guardrail
# test fails while the page is stale.
[doc('Rewrite the platform-support table in docs/reference/platform-support.md.')]
gensupportref:
    @echo "Generating the platform-support table..."
    go run ./cmd/gensupportref docs/reference/platform-support.md

# Clean build artifacts
[doc('Delete the build outputs, the app bundles and the lint cache.')]
clean:
    @echo "Cleaning build artifacts..."
    rm -rf bin/
    rm -rf build/
    rm -rf *.app
    rm -f cmd/neru/rsrc_windows_*.syso
    rm -rf "{{ GOLANGCI_LINT_CACHE }}"
    @echo "✓ Clean complete"

# golangci-lint cache, one per checkout.
#
# The default is one shared host directory. Agent worktrees under
# .claude/worktrees/ wrote to it too, and a removed worktree left stale entries
# that the next `just fmt` elsewhere reported as lint failures on paths that no
# longer existed. A per-checkout cache stays warm, goes away with the checkout
# or `just clean`, and is gitignored. lint-cross sets its own.
export GOLANGCI_LINT_CACHE := justfile_directory() / ".golangci-cache"

# Format code
[doc('Format the Go sources with golangci-lint and the Objective-C ones.')]
fmt:
    @echo "Formatting Go files..."
    golangci-lint fmt
    golangci-lint run --fix
    @echo "Formatting Objective-C files..."
    @find internal/adapter \( -name "*.h" -o -name "*.m" -o -name "*.c" \) -exec sh -c 'case "$1" in *.c) af=file.c;; *) af=file.m;; esac; clang-format -i --style=file --assume-filename="$af" "$1"' _ {} \;
    @echo "✓ Format complete"

# Lint code (Go via golangci-lint, Objective-C via clang-tidy)
[doc('Lint the Go and the Objective-C sources.')]
lint: lint-go lint-objc

# Lint Go code
[doc('Lint the Go sources with golangci-lint.')]
lint-go:
    @echo "Linting Go code..."
    golangci-lint run
    @echo "✓ Go lint complete"

# Lint Objective-C with the clang static analyzer (clang-tidy, from oku.toml).
# macOS only, since the .m files need the macOS SDK.
#
# Excluded checks:
#  - optin.osx.cocoa.localizability: Neru is not localized.
#  - deadcode.DeadStores: the eventtap bridge copies old table refs to locals
#    and nils them after unlocking so ARC frees the tables outside the lock.
#  - optin.performance.GCDAntipattern: permission prompts are called from Go
#    through a synchronous bridge, so blocking on a semaphore is intended.
[doc('Lint the Objective-C sources with the clang analyzer, on macOS only.')]
lint-objc:
    #!/usr/bin/env bash
    set -euo pipefail
    if [ "$(uname -s)" != "Darwin" ]; then
        echo "Skipping Objective-C lint: requires the macOS SDK"
        exit 0
    fi
    if ! command -v clang-tidy >/dev/null 2>&1; then
        echo "clang-tidy not found — run 'oku sync' (oku.toml provides it)" >&2
        exit 1
    fi
    echo "Linting Objective-C files (clang-tidy)..."
    SDK=$(xcrun --show-sdk-path)
    CHECKS='-*,clang-analyzer-*,-clang-analyzer-optin.osx.cocoa.localizability*,-clang-analyzer-deadcode.DeadStores,-clang-analyzer-optin.performance.GCDAntipattern'
    export SDK CHECKS
    find internal -name '*.m' -print0 | xargs -0 -P 4 -n 1 bash -c '
        out=$(clang-tidy --quiet --checks="$CHECKS" "$1" -- \
            -x objective-c -fobjc-arc -fmodules -mmacosx-version-min=14.0 \
            -isysroot "$SDK" 2>/dev/null)
        if echo "$out" | grep -q "warning:"; then
            echo "$out"
            exit 1
        fi
    ' _
    echo "✓ Objective-C lint complete"

# Vet
[doc('Run go vet over the host build.')]
vet:
    @echo "Vetting code..."
    go vet ./...
    @echo "✓ Vet complete"

# Vet the Linux and Windows builds, tests included.
#
# `just vet` only checks the host's build tags. CGO is off here, so the
# cgo-only Linux backends (X11, wlroots) still need a cross toolchain or CI.
[doc('Run go vet over the Linux and Windows builds too, with CGO off.')]
vet-cross:
    @echo "Vetting for linux/amd64 (CGO off)..."
    GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go vet ./...
    @echo "Vetting for windows/amd64 (CGO off)..."
    GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...
    @echo "✓ Cross-platform vet complete"

# CGO libraries come from the distro, not oku (oku.toml is the toolchain only).
# Package lists match docs/contributing/development.md#build-dependencies.
[linux]
[doc('Install the system libraries a Linux build links against, with sudo.')]
linux-deps:
    #!/usr/bin/env bash
    set -euo pipefail
    if command -v apt-get >/dev/null 2>&1; then
        sudo apt-get update
        sudo apt-get install -y \
            build-essential pkg-config \
            libcairo2-dev libwayland-dev libx11-dev libxtst-dev libxrandr-dev \
            libxrender-dev libxext-dev libxfixes-dev libxkbcommon-dev \
            libei-dev liboeffis-dev libfontconfig-dev \
            libtesseract-dev tesseract-ocr-eng libpipewire-0.3-dev \
            wayland-protocols fonts-dejavu-core
    elif command -v dnf >/dev/null 2>&1; then
        sudo dnf install -y \
            gcc pkgconf-pkg-config \
            cairo-devel wayland-devel libX11-devel libXtst-devel libXrandr-devel \
            libXrender-devel libXext-devel libXfixes-devel libxkbcommon-devel \
            libei-devel fontconfig-devel \
            tesseract-devel tesseract-langpack-eng pipewire-devel \
            wayland-protocols-devel \
            dejavu-sans-fonts dejavu-serif-fonts dejavu-sans-mono-fonts
    elif command -v pacman >/dev/null 2>&1; then
        sudo pacman -S --needed \
            base-devel pkgconf \
            cairo wayland libx11 libxtst libxrandr libxrender libxext libxfixes \
            libxkbcommon libei fontconfig \
            tesseract tesseract-data-eng libpipewire wayland-protocols ttf-dejavu
    else
        echo "no apt-get, dnf or pacman here, see docs/contributing/development.md#build-dependencies" >&2
        exit 1
    fi

# Run the Linux test suite locally in a container.
#
# Runs the linux-tagged tests instead of only type-checking them. The image
# matches the Linux CI job (same dev packages, CGO on, no DISPLAY or
# WAYLAND_DISPLAY). Docker caches it after the first run.
#
# Needs a running Docker daemon.
[doc('Run the Linux test suite in a CI-equivalent Docker container.')]
test-linux:
    #!/usr/bin/env bash
    set -euo pipefail
    echo "Building the Linux CI-equivalent image (cached after first run)..."
    docker build -q -t neru-linux-ci - >/dev/null <<'DOCKERFILE'
    FROM golang:1.27
    RUN apt-get update -qq && apt-get install -y -qq \
        libcairo2-dev libwayland-dev libx11-dev libxtst-dev libxrandr-dev \
        libxrender-dev libxext-dev libxfixes-dev libxkbcommon-dev \
        libei-dev liboeffis-dev libfontconfig-dev \
        libtesseract-dev tesseract-ocr-eng libpipewire-0.3-dev \
        pkg-config >/dev/null 2>&1
    DOCKERFILE
    echo "Running the Linux test suite (CGO on, headless)..."
    docker run --rm -v "$PWD":/src -w /src \
        -e CGO_ENABLED=1 -e GOCACHE=/tmp/gocache -e GOMODCACHE=/tmp/gomod \
        neru-linux-ci go test -count=1 -timeout 900s ./...
    echo "✓ Linux test suite passed"

# Run the tests with CGO off on a Linux host. The no-cgo backends and their
# *_nocgo_test.go files only build this way. CI's Linux leg runs it.
# test-linux-nocgo does the same in Docker.
[linux]
[doc('Run the test suite with CGO off, which builds the no-cgo Linux backends.')]
test-nocgo:
    CGO_ENABLED=0 go test -count=1 ./...

# Same as test-linux but with CGO off, exercising the no-cgo Linux backends.
[doc('Run the Linux test suite in a Docker container with CGO off.')]
test-linux-nocgo:
    @echo "Running the Linux test suite in a container (CGO off)..."
    docker run --rm -v "$PWD":/src -w /src \
        -e CGO_ENABLED=0 -e GOCACHE=/tmp/gocache -e GOMODCACHE=/tmp/gomod \
        golang:1.27 go test -count=1 -timeout 600s ./...
    @echo "✓ Linux no-cgo test suite passed"

# Compile every package and its test binary for Windows.
#
# Windows tests can't run from macOS or Linux, so this is the best check
# here. It catches what `go vet` does plus link-time failures.
[doc('Compile every package and its test binary for Windows.')]
test-windows-compile:
    #!/usr/bin/env bash
    set -euo pipefail
    echo "Compiling Windows test binaries..."
    failed=0
    for pkg in $(go list ./...); do
        if ! GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -c -o /dev/null "$pkg" >/tmp/neru-win.log 2>&1; then
            if ! grep -q "no test files\|no non-test Go files\|build constraints exclude all Go files" /tmp/neru-win.log; then
                echo "FAIL: $pkg"; cat /tmp/neru-win.log; failed=1
            fi
        fi
    done
    [ "$failed" = "0" ] || exit 1
    echo "✓ Windows test binaries compile"

# Lint the Linux and Windows builds.
#
# `just lint` only covers the host's build tags. This runs in the Linux CI
# image (CGO on, native headers) with the golangci-lint version from oku.lock.
#
# Needs a running Docker daemon.
[doc('Lint the Linux and Windows builds in a Docker container.')]
lint-cross:
    #!/usr/bin/env bash
    set -euo pipefail
    echo "Building the Linux lint image (cached after first run)..."
    docker build -q -t neru-linux-ci - >/dev/null <<'BASE'
    FROM golang:1.27
    RUN apt-get update -qq && apt-get install -y -qq \
        libcairo2-dev libwayland-dev libx11-dev libxtst-dev libxrandr-dev \
        libxrender-dev libxext-dev libxfixes-dev libxkbcommon-dev \
        libei-dev liboeffis-dev libfontconfig-dev \
        libtesseract-dev tesseract-ocr-eng libpipewire-0.3-dev \
        pkg-config >/dev/null 2>&1
    BASE
    docker build -q -t neru-linux-lint - >/dev/null <<'LINT'
    FROM neru-linux-ci
    RUN go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
    LINT
    echo "Linting for linux/amd64 (CGO on)..."
    docker run --rm -v "$PWD":/src -w /src \
        -e GOCACHE=/tmp/gocache -e GOMODCACHE=/tmp/gomod -e GOLANGCI_LINT_CACHE=/tmp/glcache \
        neru-linux-lint golangci-lint run
    echo "Linting for windows/amd64 (CGO off)..."
    docker run --rm -v "$PWD":/src -w /src \
        -e GOOS=windows -e GOARCH=amd64 -e CGO_ENABLED=0 \
        -e GOCACHE=/tmp/gocache -e GOMODCACHE=/tmp/gomod -e GOLANGCI_LINT_CACHE=/tmp/glcache \
        neru-linux-lint golangci-lint run
    echo "✓ Cross-platform lint complete"

# Every check for other platforms that runs without pushing.
#
# Leaves out lint-cross and test-linux, which need Docker.
[doc('Type-check the Linux and Windows builds without Docker or a cross toolchain.')]
check-cross: vet-cross test-windows-compile
    @echo "✓ Cross-platform checks complete (run 'just lint-cross' and 'just test-linux' for real Linux runs)"

# Scan dependencies for known vulnerabilities.
#
# govulncheck only reports a CVE when the vulnerable symbol is reachable, and
# follows GOOS/GOARCH, so CI runs it on all three platforms. The tool version
# is fixed but the vulnerability database is fetched at run time.
[doc('Scan the dependencies for known vulnerabilities with govulncheck.')]
vuln:
    @echo "Scanning for known vulnerabilities..."
    go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...
    @echo "✓ No known vulnerabilities"

# Run unit tests with coverage and print the total.
#
# Unit tests only. Integration results depend on permissions, the screen and
# the socket, not the code.
#
# -coverpkg=./... credits code exercised from other packages too. Without it
# the action sequence executor read 0% instead of 77%.
[doc('Run the unit tests with coverage and print the total.')]
coverage:
    #!/usr/bin/env bash
    set -euo pipefail
    echo "Running unit tests with coverage..."
    go test -coverprofile=coverage.txt -covermode=atomic -coverpkg=./... ./...
    go tool cover -func=coverage.txt | tail -1
    echo "✓ Coverage profile written to coverage.txt"

# Render the coverage profile as a browsable HTML report.
[doc('Render the coverage profile as a browsable HTML report.')]
coverage-html: coverage
    go tool cover -html=coverage.txt -o coverage.html
    @echo "✓ Coverage report written to coverage.html"

# Count non-blank lines of tracked Go, Objective-C and C by the layers in
# AGENTS.md (Architecture). The macOS, Linux and Windows rows take the
# OS-specific files, so layer rows count only shared code. A file is
# OS-specific when a path segment or filename suffix names the OS, or its
# //go:build line uses && and builds on one OS only. Objective-C is macOS,
# and atspi, kwin and gnomeshell are Linux. Comments start with //, and in
# native files also /* or *. Tests are _test.go, testdata, the port mocks and
# internal/schematest. The native column is Objective-C and C.
# wayland-scanner output gets its own line.
[doc('Count lines of code by layer and platform, then docs.')]
loc:
    #!/usr/bin/env bash
    set -euo pipefail
    git ls-files '*.go' '*.m' '*.h' '*.c' | awk '
    BEGIN {
        n = split("domain ports app config cli client adapters darwin linux windows support tooling guardrails", order, " ")
        split("darwin linux windows", oses, " ")
        name["domain"] = "domain"; name["ports"] = "ports"; name["app"] = "app (modes, services)"
        name["config"] = "config"; name["cli"] = "cli and entry point"; name["client"] = "public Go client"
        name["adapters"] = "adapters, shared"; name["darwin"] = "macOS"; name["linux"] = "Linux"
        name["windows"] = "Windows"; name["support"] = "derrors, ipc, schemas"
        name["tooling"] = "doc generators"; name["guardrails"] = "architecture guardrails"
    }
    {
        file = $0
        native = file ~ /\.(m|h|c)$/
        if (native && file ~ /\/wlr_protocol\//) {
            while ((getline line < file) > 0) if (line !~ /^[[:space:]]*$/) generated++
            close(file)
            next
        }
        np = split(file, part, "/")
        g = (part[1] == "internal") ? part[2] : part[1]
        if (g == "adapter") g = "adapters"
        else if (g == "configschema" || g == "configs") g = "config"
        else if (g == "cmd") g = (part[2] == "neru") ? "cli" : "tooling"
        else if (g == "derrors" || g == "ipcendpoint" || g == "ipcschema" || g == "buildinfo" || g == "schematest") g = "support"
        else if (g == "flagref" || g == "supportref" || g == "docsregion") g = "tooling"
        else if (g == "architecture") g = "guardrails"
        os = ""
        for (i = 1; i < np; i++) {
            if (part[i] == "darwin" || part[i] == "linux" || part[i] == "windows") os = part[i]
            else if (part[i] == "atspi" || part[i] == "kwin" || part[i] == "gnomeshell") os = "linux"
        }
        if (os == "" && match(file, /_(darwin|linux|windows)(_test)?\.go$/)) {
            os = substr(file, RSTART + 1); sub(/(_test)?\.go$/, "", os)
        }
        if (os == "" && file ~ /\.m$/) os = "darwin"
        if (os == "" && file ~ /\.go$/) {
            if ((getline tag < file) > 0 && tag ~ /^\/\/go:build / && tag !~ /\|\|/) {
                allowed = 0
                for (k = 1; k <= 3; k++) {
                    o = oses[k]
                    if (tag ~ ("[ (&]" o "([ )&]|$)")) { allowed = 1; found = o; break }
                    if (tag !~ ("!" o)) { allowed++; found = o }
                }
                if (allowed == 1) os = found
            }
            close(file)
        }
        if (os != "") g = os
        # A folder no layer names yet still counts, under its own name.
        if (!(g in name)) { name[g] = g; order[++n] = g }
        test = file ~ /_test\.go$/ || file ~ /\/(testdata|mocks|schematest)\//
        while ((getline line < file) > 0) {
            if (line ~ /^[[:space:]]*$/) continue
            if (test) tests[g]++
            else if (line ~ /^[[:space:]]*\/\// || (native && line ~ /^[[:space:]]*(\/\*|\*)/)) comments[g]++
            else { code[g]++; if (native) nat[g]++ }
        }
        close(file)
    }
    END {
        printf "%-26s %7s %9s %7s %7s\n", "", "code", "comments", "tests", "native"
        for (i = 1; i <= n; i++) {
            g = order[i]
            if (g == "adapters" || g == "support") print ""
            printf "%-26s %7d %9d %7d %7d\n", name[g], code[g], comments[g], tests[g], nat[g]
            c += code[g]; m += comments[g]; t += tests[g]; v += nat[g]
        }
        printf "\n%-26s %7d %9d %7d %7d\n", "total", c, m, t, v
        printf "%-26s %7d\n", "wayland-scanner output", generated
    }'
    lines() { git ls-files "$@" | xargs cat | grep -cv '^[[:space:]]*$'; }
    echo
    printf '%-26s %7d\n' "user docs" "$(lines README.md 'docs/guide/*.md' 'docs/concepts/*.md' 'docs/reference/*.md')"
    printf '%-26s %7d\n' "contributor docs" "$(lines CONTRIBUTING.md CONTEXT.md 'docs/contributing/*.md' 'docs/project/*.md')"
    printf '%-26s %7d\n' "decision records" "$(lines 'docs/adr/*.md')"
    printf '%-26s %7d\n' "agent guides and skills" "$(lines '*AGENTS.md' '.agents/*.md' '.claude/agents/*.md')"
    printf '%-26s %7d\n' "shipped configs" "$(lines 'configs/*.toml')"
    printf '%-26s %7d\n' "website" "$(lines 'website/src/*.astro' 'website/src/*.ts' 'website/src/*.mjs' 'website/src/*.css')"

# Download dependencies
[doc('Download the module dependencies and tidy go.mod.')]
deps:
    @echo "Downloading dependencies..."
    go mod download
    go mod tidy
    @echo "✓ Dependencies updated"

# Verify dependencies
[doc('Verify the downloaded module dependencies against go.sum.')]
verify:
    @echo "Verifying dependencies..."
    go mod verify
    @echo "✓ Dependencies verified"

# Generate icon.icns from a source PNG (e.g., just generate-icns icon-1024.png)
[doc('Generate resources/icon.icns from a source PNG.')]
generate-icns SOURCE:
    #!/usr/bin/env bash
    set -euo pipefail
    echo "Generating icon.icns from {{ SOURCE }}..."
    ICONSET="icon.iconset"
    mkdir -p "$ICONSET"
    sips -z 16 16     "{{ SOURCE }}" --out "$ICONSET/icon_16x16.png"      >/dev/null
    sips -z 32 32     "{{ SOURCE }}" --out "$ICONSET/icon_16x16@2x.png"   >/dev/null
    sips -z 32 32     "{{ SOURCE }}" --out "$ICONSET/icon_32x32.png"      >/dev/null
    sips -z 64 64     "{{ SOURCE }}" --out "$ICONSET/icon_32x32@2x.png"   >/dev/null
    sips -z 128 128   "{{ SOURCE }}" --out "$ICONSET/icon_128x128.png"    >/dev/null
    sips -z 256 256   "{{ SOURCE }}" --out "$ICONSET/icon_128x128@2x.png" >/dev/null
    sips -z 256 256   "{{ SOURCE }}" --out "$ICONSET/icon_256x256.png"    >/dev/null
    sips -z 512 512   "{{ SOURCE }}" --out "$ICONSET/icon_256x256@2x.png" >/dev/null
    sips -z 512 512   "{{ SOURCE }}" --out "$ICONSET/icon_512x512.png"    >/dev/null
    sips -z 1024 1024 "{{ SOURCE }}" --out "$ICONSET/icon_512x512@2x.png" >/dev/null
    iconutil -c icns "$ICONSET" -o resources/icon.icns
    rm -rf "$ICONSET"
    echo "✓ Generated resources/icon.icns"

# Generate systray tray icon PNGs from source PNGs
# Resizes to 44x44 pixels (22pt @2x retina for macOS menu bar)
# Usage: just generate-tray-icons active.png disabled.png
[doc('Generate the two 44x44 systray icons from source PNGs.')]
generate-tray-icons ACTIVE DISABLED:
    #!/usr/bin/env bash
    set -euo pipefail
    echo "Generating tray icons..."
    TRAY_DIR="internal/app/components/systray/resources"
    mkdir -p "$TRAY_DIR"
    sips -z 44 44 "{{ ACTIVE }}"   --out "$TRAY_DIR/tray-icon.png"          >/dev/null
    sips -z 44 44 "{{ DISABLED }}" --out "$TRAY_DIR/tray-icon-disabled.png"  >/dev/null
    echo "✓ Generated $TRAY_DIR/tray-icon.png (44×44, 22pt @2x)"
    echo "✓ Generated $TRAY_DIR/tray-icon-disabled.png (44×44, 22pt @2x)"

# Generate all icons from source PNGs

# Usage: just generate-icons app-icon.png tray-active.png tray-disabled.png
[doc('Generate the app icon and both systray icons from source PNGs.')]
generate-icons APP_ICON TRAY_ACTIVE TRAY_DISABLED:
    just generate-icns {{ APP_ICON }}
    just generate-tray-icons {{ TRAY_ACTIVE }} {{ TRAY_DISABLED }}
    @echo "✓ All icons generated"

# =============================================================================
# Wayland Protocol Generation
# =============================================================================
# Downloads Wayland protocol XMLs from upstream and generates wayland-scanner
# headers and private code.
#
# Protocols are sourced from:
# - wlroots: https://gitlab.freedesktop.org/wlroots/wlroots/-/tree/master/protocol
# - wlr-protocols: https://gitlab.freedesktop.org/wlroots/wlr-protocols/-/tree/master/unstable
# - wayland-protocols: https://gitlab.freedesktop.org/wayland/wayland-protocols/-/tree/master

PROTOCOL_DIR := "protocol"
WLR_PROTOCOL_DIR := "internal/adapter/platform/linux/wlr_protocol"

# Download Wayland protocol XMLs from canonical upstream repositories
[doc('Download the Wayland protocol XMLs from their upstream repositories.')]
fetch-protocols:
    @echo "Fetching Wayland protocol XMLs..."
    mkdir -p {{ PROTOCOL_DIR }}
    curl -fsSL "https://gitlab.freedesktop.org/wlroots/wlroots/-/raw/master/protocol/wlr-layer-shell-unstable-v1.xml" -o {{ PROTOCOL_DIR }}/wlr-layer-shell-unstable-v1.xml
    curl -fsSL "https://gitlab.freedesktop.org/wlroots/wlroots/-/raw/master/protocol/virtual-keyboard-unstable-v1.xml" -o {{ PROTOCOL_DIR }}/virtual-keyboard-unstable-v1.xml
    curl -fsSL "https://gitlab.freedesktop.org/wlroots/wlr-protocols/-/raw/master/unstable/wlr-virtual-pointer-unstable-v1.xml" -o {{ PROTOCOL_DIR }}/wlr-virtual-pointer-unstable-v1.xml
    curl -fsSL "https://gitlab.freedesktop.org/wayland/wayland-protocols/-/raw/master/unstable/xdg-output/xdg-output-unstable-v1.xml" -o {{ PROTOCOL_DIR }}/xdg-output-unstable-v1.xml
    curl -fsSL "https://gitlab.freedesktop.org/wayland/wayland-protocols/-/raw/master/stable/xdg-shell/xdg-shell.xml" -o {{ PROTOCOL_DIR }}/xdg-shell.xml
    curl -fsSL "https://gitlab.freedesktop.org/wayland/wayland-protocols/-/raw/master/unstable/relative-pointer/relative-pointer-unstable-v1.xml" -o {{ PROTOCOL_DIR }}/relative-pointer-unstable-v1.xml
    curl -fsSL "https://gitlab.freedesktop.org/wlroots/wlr-protocols/-/raw/master/unstable/wlr-foreign-toplevel-management-unstable-v1.xml" -o {{ PROTOCOL_DIR }}/wlr-foreign-toplevel-management-unstable-v1.xml
    curl -fsSL "https://gitlab.freedesktop.org/wlroots/wlr-protocols/-/raw/master/unstable/wlr-screencopy-unstable-v1.xml" -o {{ PROTOCOL_DIR }}/wlr-screencopy-unstable-v1.xml
    curl -fsSL "https://gitlab.freedesktop.org/wayland/wayland-protocols/-/raw/master/stable/viewporter/viewporter.xml" -o {{ PROTOCOL_DIR }}/viewporter.xml
    curl -fsSL "https://gitlab.freedesktop.org/wayland/wayland-protocols/-/raw/master/staging/fractional-scale/fractional-scale-v1.xml" -o {{ PROTOCOL_DIR }}/fractional-scale-v1.xml
    curl -fsSL "https://gitlab.freedesktop.org/wayland/wayland-protocols/-/raw/main/staging/ext-foreign-toplevel-list/ext-foreign-toplevel-list-v1.xml" -o {{ PROTOCOL_DIR }}/ext-foreign-toplevel-list-v1.xml
    curl -fsSL "https://gitlab.freedesktop.org/wayland/wayland-protocols/-/raw/main/staging/ext-workspace/ext-workspace-v1.xml" -o {{ PROTOCOL_DIR }}/ext-workspace-v1.xml
    curl -fsSL "https://raw.githubusercontent.com/pop-os/cosmic-protocols/main/unstable/cosmic-toplevel-info-unstable-v1.xml" -o {{ PROTOCOL_DIR }}/cosmic-toplevel-info-unstable-v1.xml
    curl -fsSL "https://raw.githubusercontent.com/pop-os/cosmic-protocols/main/unstable/cosmic-workspace-unstable-v1.xml" -o {{ PROTOCOL_DIR }}/cosmic-workspace-unstable-v1.xml
    @echo "✓ Protocol XMLs downloaded to {{ PROTOCOL_DIR }}/"

# Generate wayland-scanner files from XMLs
[doc('Generate the wayland-scanner headers and code from the XMLs.')]
generate-protocols:
    @echo "Generating wayland-scanner protocol files..."
    mkdir -p {{ WLR_PROTOCOL_DIR }}

    # xdg-shell (stable)
    wayland-scanner client-header < {{ PROTOCOL_DIR }}/xdg-shell.xml > {{ WLR_PROTOCOL_DIR }}/xdg-shell.h
    wayland-scanner private-code < {{ PROTOCOL_DIR }}/xdg-shell.xml > {{ WLR_PROTOCOL_DIR }}/xdg-shell.c

    # xdg-output (unstable)
    wayland-scanner client-header < {{ PROTOCOL_DIR }}/xdg-output-unstable-v1.xml > {{ WLR_PROTOCOL_DIR }}/xdg-output.h
    wayland-scanner private-code < {{ PROTOCOL_DIR }}/xdg-output-unstable-v1.xml > {{ WLR_PROTOCOL_DIR }}/xdg-output.c

    # wlr-layer-shell (unstable)
    wayland-scanner client-header < {{ PROTOCOL_DIR }}/wlr-layer-shell-unstable-v1.xml > {{ WLR_PROTOCOL_DIR }}/layer-shell.h
    wayland-scanner private-code < {{ PROTOCOL_DIR }}/wlr-layer-shell-unstable-v1.xml > {{ WLR_PROTOCOL_DIR }}/layer-shell.c

    # wlr-virtual-pointer (unstable)
    wayland-scanner client-header < {{ PROTOCOL_DIR }}/wlr-virtual-pointer-unstable-v1.xml > {{ WLR_PROTOCOL_DIR }}/virtual-pointer.h
    wayland-scanner private-code < {{ PROTOCOL_DIR }}/wlr-virtual-pointer-unstable-v1.xml > {{ WLR_PROTOCOL_DIR }}/virtual-pointer.c

    # virtual-keyboard (unstable)
    wayland-scanner client-header < {{ PROTOCOL_DIR }}/virtual-keyboard-unstable-v1.xml > {{ WLR_PROTOCOL_DIR }}/virtual-keyboard.h
    wayland-scanner private-code < {{ PROTOCOL_DIR }}/virtual-keyboard-unstable-v1.xml > {{ WLR_PROTOCOL_DIR }}/virtual-keyboard.c

    # relative-pointer (unstable)
    wayland-scanner client-header < {{ PROTOCOL_DIR }}/relative-pointer-unstable-v1.xml > {{ WLR_PROTOCOL_DIR }}/relative-pointer-unstable-v1.h
    wayland-scanner private-code < {{ PROTOCOL_DIR }}/relative-pointer-unstable-v1.xml > {{ WLR_PROTOCOL_DIR }}/relative-pointer-unstable-v1.c

    # wlr-foreign-toplevel-management (unstable), for focused-app app_id tracking
    wayland-scanner client-header < {{ PROTOCOL_DIR }}/wlr-foreign-toplevel-management-unstable-v1.xml > {{ WLR_PROTOCOL_DIR }}/foreign-toplevel.h
    wayland-scanner private-code < {{ PROTOCOL_DIR }}/wlr-foreign-toplevel-management-unstable-v1.xml > {{ WLR_PROTOCOL_DIR }}/foreign-toplevel.c

    # wlr-screencopy (unstable), reads output pixels back for the vision hint strategy
    wayland-scanner client-header < {{ PROTOCOL_DIR }}/wlr-screencopy-unstable-v1.xml > {{ WLR_PROTOCOL_DIR }}/screencopy.h
    wayland-scanner private-code < {{ PROTOCOL_DIR }}/wlr-screencopy-unstable-v1.xml > {{ WLR_PROTOCOL_DIR }}/screencopy.c

    # viewporter (stable), maps an over-rendered buffer down to logical size for fractional scaling
    wayland-scanner client-header < {{ PROTOCOL_DIR }}/viewporter.xml > {{ WLR_PROTOCOL_DIR }}/viewporter.h
    wayland-scanner private-code < {{ PROTOCOL_DIR }}/viewporter.xml > {{ WLR_PROTOCOL_DIR }}/viewporter.c

    # fractional-scale (staging), for the compositor's preferred per-surface fractional scale
    wayland-scanner client-header < {{ PROTOCOL_DIR }}/fractional-scale-v1.xml > {{ WLR_PROTOCOL_DIR }}/fractional-scale-v1.h
    wayland-scanner private-code < {{ PROTOCOL_DIR }}/fractional-scale-v1.xml > {{ WLR_PROTOCOL_DIR }}/fractional-scale-v1.c

    # ext-foreign-toplevel-list (staging), for app_id/title on compositors without the wlr manager (cosmic-comp)
    wayland-scanner client-header < {{ PROTOCOL_DIR }}/ext-foreign-toplevel-list-v1.xml > {{ WLR_PROTOCOL_DIR }}/ext-foreign-toplevel-list-v1.h
    wayland-scanner private-code < {{ PROTOCOL_DIR }}/ext-foreign-toplevel-list-v1.xml > {{ WLR_PROTOCOL_DIR }}/ext-foreign-toplevel-list-v1.c

    # cosmic-toplevel-info (unstable), for the activated state and global geometry of every toplevel on cosmic-comp
    wayland-scanner client-header < {{ PROTOCOL_DIR }}/cosmic-toplevel-info-unstable-v1.xml > {{ WLR_PROTOCOL_DIR }}/cosmic-toplevel-info.h
    wayland-scanner private-code < {{ PROTOCOL_DIR }}/cosmic-toplevel-info-unstable-v1.xml > {{ WLR_PROTOCOL_DIR }}/cosmic-toplevel-info.c

    # ext-workspace and cosmic-workspace, linked only because cosmic-toplevel-info's events name their handles
    wayland-scanner client-header < {{ PROTOCOL_DIR }}/ext-workspace-v1.xml > {{ WLR_PROTOCOL_DIR }}/ext-workspace-v1.h
    wayland-scanner private-code < {{ PROTOCOL_DIR }}/ext-workspace-v1.xml > {{ WLR_PROTOCOL_DIR }}/ext-workspace-v1.c
    wayland-scanner client-header < {{ PROTOCOL_DIR }}/cosmic-workspace-unstable-v1.xml > {{ WLR_PROTOCOL_DIR }}/cosmic-workspace.h
    wayland-scanner private-code < {{ PROTOCOL_DIR }}/cosmic-workspace-unstable-v1.xml > {{ WLR_PROTOCOL_DIR }}/cosmic-workspace.c
    @echo "✓ Protocol files generated in {{ WLR_PROTOCOL_DIR }}/"

# Download and generate all Wayland protocols
[doc('Download the Wayland protocol XMLs and generate their code.')]
generate-all-protocols: fetch-protocols generate-protocols
    @echo "✓ All Wayland protocols downloaded and generated"

# The docs site in website/ renders docs/ without copying it. Nightly is this
# checkout's docs/, latest is the newest v* tag's (website/scripts/build.sh).
# Node comes from website/oku.toml, not the root one.
[doc('Install the docs site dependencies from website/package-lock.json.')]
website-install:
    website/scripts/with-node.sh npm ci

[doc('Serve the docs site with live reload, rendering this checkout as nightly.')]
website-dev:
    ASTRO_TELEMETRY_DISABLED=1 website/scripts/with-node.sh npx astro dev

[doc('Build the docs site, latest tag at the root and this checkout under nightly/.')]
website-build:
    website/scripts/with-node.sh ./scripts/build.sh

[doc('Serve the built docs site the way GitHub Pages does, 404 page included.')]
website-preview:
    website/scripts/with-node.sh node scripts/serve.mjs

[doc('Type-check the docs site.')]
website-check:
    ASTRO_TELEMETRY_DISABLED=1 website/scripts/with-node.sh npx astro check
