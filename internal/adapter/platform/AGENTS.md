# Platform adapters — contracts

The One Rule (root `AGENTS.md`) matters most here. Non-darwin-tagged code never imports `platform/darwin`. It goes through `ports.SystemPort` or a build-tagged dispatch pair. `docs/contributing/architecture.md` ("The One Rule") says what the two enforcers exempt and why there are two. Read it before assuming a package is or is not covered.

The exemptions are file shapes. A new darwin backend needs no edit anywhere, and a directory named `darwin` that is not darwin-only would silently open the rule.

- **Start at `profile.go`.** It is the source of truth for each subsystem's backend family and whether a backend needs CGO (decided per backend, not per OS).
- **File slots.** Use an existing slot. Don't invent layout: `*_darwin.go`, `*_windows.go`, `*_linux.go`, `*_other.go` (non-target fallback), `*_linux_common.go`, `*_linux_x11.go`, `*_linux_wayland.go`, `*_linux_wayland_<compositor>.go`.
- In a directory that is already one platform (`platform/linux/`, `overlay/linux/`, …) drop the OS token, since the directory names it: `system_x11_cgo.go`, not `system_linux_x11_cgo.go`. `docs/contributing/porting.md` ("File Layout Rules") has the table and what each slot holds today. `internal/architecture/platform_slots_test.go` fails on a misplaced file.
- **Factory.** `factory.go` and its build-tagged siblings are the only place that picks a `ports.SystemPort`. `internal/adapter/mouse` picks the mouse port. Its Linux backend, `platform/linux/inject`, imports `eventtap/linux`, which imports this package, so a factory here cannot reach it.
- **Linux compositor.** Linux adds a runtime axis. `backend_linux.go` detects the live compositor (wlroots / KDE / GNOME / other) and holds everything named after it, such as `IsWayland` and the `display_server` label. Never probe the compositor elsewhere. Ask `DetectLinuxBackend`. `internal/architecture/compositor_detector_test.go` checks this by confining the desktop-identity variables (`XDG_CURRENT_DESKTOP`, `XDG_SESSION_TYPE`, …) to that file.
- The wlroots socket trio (`SWAYSOCK`, `NIRI_SOCKET`, `HYPRLAND_INSTANCE_SIGNATURE`) says which compositor CLI to shell out to, which the backend enum cannot. Code may read it, but only after the backend is known and never to decide it. `internal/architecture/compositor_socket_test.go` checks that and lists the files allowed to read it.
- **Stubs are loud.** Return `derrors.CodeNotSupported` whenever the signature has an error to carry it. Never return a silent no-op.
- **Permission bools.** A `bool` result has no error to carry, and `true` is not a silent no-op. `SystemPort.CheckScreenCapturePermission` and `platform.CheckAccessibilityPermissions` report "this platform has no such gate" where there is none, as `ports/system.go` specifies. Where there is a gate they report it. That bool is a live consent state on macOS and on Linux's `wayland-kde`, whose portal ScreenCast grant is the only way to read a KWin screen. Making them loud would re-prompt forever for consent already granted.
- **Stub contract tests** check loudness per subsystem, not for every stub in the tree. Each lives beside its stub as `*stub_contract*_test.go`. The ones that exist:
  - `platform/linux/system_stub_contract_test.go`
  - `overlay/linux/stub_contract_test.go`
  - `eventtap/linux/global_hotkey_stub_contract_nocgo_test.go`
  - `vision/adapter_stub_contract_linux_test.go` and `vision/adapter_stub_contract_windows_test.go`. The port is implemented on both, so these check the *shape* of every result instead of a refusal. Capture and recognition each return a result or a reason, never neither and never both. On Windows the only `CodeNotSupported` recognition may return is for a missing OCR language pack, and it has to say so.
  - `scroll_modifier_stub_contract_test.go`, `scroll_stub_contract_nocgo_test.go` and `click_stub_contract_test.go` in `platform/linux/inject`
  - `appwatcher/ui_watch_stub_contract_test.go`
  - `overlay_stub_contract_other_test.go` in each of `overlay/render/{grid,hints,modeindicator}`
- Read the scroll nocgo one before adding a background path anywhere. It checks that `smooth_scroll` cannot turn a loud `CodeNotSupported` into silence. The backend is detected from the environment and says nothing about whether this build can inject.
- Write a new contract test when a caller could read the stub's `nil` as success.
- Keep `ports/capabilities.go` / `capability_presets.go` honest. A stub reports `stub`, not `supported` (`neru doctor` reports this matrix).
- **Coordinates.** Shared code uses global top-left origin, Y down, unscaled pixels. Cocoa's bottom-left flip happens inside the darwin adapter, written out at each site that needs it (there is no single flip helper). The rule only requires that no flipped value reaches shared Go. `docs/contributing/architecture.md` ("Coordinate System") has the detail, including which packages are *not* where a flip lives.
- **`linux/wlr_protocol/` is generated** (`just generate-all-protocols`). Never hand-edit it.

Cross-compile every platform you touch (`just build-linux`, `just build-windows`). Build tags hide breakage from a host-only build. The `neru-add-platform-feature` skill has the full checklist. Run the `platform-boundary-reviewer` agent on the diff before opening a PR.
