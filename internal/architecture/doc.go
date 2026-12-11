// Package architecture holds the guardrail tests for the codebase's shape.
// Each rule fails `just test` when broken. Exemption lists are self-checking,
// so a stale entry fails and a list can only shrink.
//
// Every guardrail has a file named for it, listed below.
// doc_inventory_test.go fails when the list and the directory disagree:
//
//   - agent_contract_test.go: an AGENTS.md beside every CLAUDE.md symlink,
//     .agents/skills canonical, worktrees ignored.
//   - client_package_test.go: the public client package imports only the
//     standard library, the endpoint lookup, internal/derrors and the Windows
//     pipe libraries. No daemon packages.
//   - cgo_includes_test.go: relative #include paths resolve, and native
//     headers are reached through internal/adapter/platform/<os>/.
//   - comment_paths_test.go: a path header, or a comment pointing at a
//     sibling source file, names a file that exists.
//   - compositor_detector_test.go: only the compositor detector reads the
//     desktop environment variables.
//   - compositor_socket_test.go: a compositor's IPC socket variable is read
//     only after the backend is detected, never to detect it.
//   - badge_metrics_test.go: the shared badge metrics and the formulas
//     macOS draws badges with agree.
//   - config_chain_test.go: every config validator reaches the ladder and
//     every schema field reaches a default.
//   - config_schema_test.go: schemas/config.schema.json matches the config
//     structs.
//   - config_derivation_test.go: derived config values are computed in the
//     chain. Readers don't recompute them.
//   - config_example_test.go: the config schema and the shipped example TOML
//     agree.
//   - daemon_log_test.go: the daemon log carries facts and no content, and
//     every service definition logs to a per-user path.
//   - darwin_entry_point_headers_test.go: every non-static Neru* darwin entry
//     point is declared in its subsystem's header.
//   - dependency_boundary_test.go: the One Rule. Only darwin-tagged code
//     imports internal/adapter/platform/darwin.
//   - doc_anchors_test.go: doc links, doc URLs to main in example configs,
//     install scripts, issue forms and skills, and doc paths the binary opens
//     all reach an existing file and heading.
//   - doc_inventory_test.go: this list, against the directory.
//   - doc_links_test.go: contributor docs name only paths that exist.
//   - foundation_slice_test.go: the test-foundation recipe holds every
//     cross-platform package, and CI runs it.
//   - guide_test_citations_test.go: every test name or test file a guide
//     names resolves.
//   - hint_placement_vocabulary_test.go: each hint placement has its own
//     HINT_PLACEMENT_* macro on macOS.
//   - hook_reference_test.go: the hooks tables in
//     docs/reference/configuration.md come from the event catalog.
//   - hotkey_delete_key_test.go: "Delete" and "Backspace" in [hotkeys] both
//     mean the backspace key on every platform.
//   - indicator_easing_test.go: macOS still eases the click indicator with
//     the Core Animation curves motion.Ease copies.
//   - ipc_schema_test.go: schemas/ipc.schema.json matches the IPC wire types.
//   - ipc_reference_test.go: docs/reference/ipc.md states the daemon's
//     protocol version, and its Commands table lists exactly the commands the
//     daemon answers.
//   - justfile_doc_test.go: every recipe in just --list has its own one-line
//     summary.
//   - justfile_parse_test.go: the shared justfile reader (recipes, what they
//     run, their attributes).
//   - keyvocab_wire_test.go: native key event emitters and keyvocab agree on
//     the wire format.
//   - layering_test.go: domain stays pure, infra doesn't import app, and app
//     reaches infra only through ports.
//   - mode_extension_switch_test.go: mode-specific behavior is an optional
//     extension, never a case in a switch over domain.Mode.
//   - mode_flag_contract_test.go: mode commands register exactly what the
//     grammar declares, and docs/reference/cli.md is generated from the
//     descriptor table.
//   - mode_lock_registry_test.go: every mode handler mutex has a place in the
//     lock order its guide gives.
//   - mode_lock_release_test.go: the mode handler releases every lock via
//     defer, in the scope that took it.
//   - mode_transition_release_test.go: an activation that exits another mode
//     keeps the keyboard and releases it at return in one deferred call.
//   - native_constants_test.go: the shared reader for .h and .m constants
//     that the language-boundary checks use.
//   - overlay_frame_test.go: an overlay Frame carries domain values only.
//   - platform_slots_test.go: platform files use the documented file slots,
//     tagged packages tag every file, package comments reach every target.
//   - platform_support_test.go: every option, mode flag and action declares
//     its platforms, and docs/reference/platform-support.md is generated from
//     those declarations.
//   - ports_test.go: every port has a mock, and every mock asserts that it
//     satisfies the interface.
//   - repo_walk_test.go: the shared repo walk, what it prunes and returns,
//     and the vacuity floor callers assert.
//   - role_vocabulary_docs_test.go: the config docs cover the current
//     semantic role vocabulary and nothing retired.
//   - subgrid_cells_test.go: subgrid rectangles are computed once, so the cell
//     drawn is the cell clicked.
//   - subgrid_keys_test.go: the subgrid key set is decided once and passed to
//     every draw that can show it.
//   - test_quality_test.go: no test swallows an error, and every test body
//     can fail.
package architecture
