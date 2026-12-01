package config

import (
	"strings"

	"github.com/y3owk1n/neru/internal/domain/action"
	"github.com/y3owk1n/neru/internal/domain/modecmd"
	"github.com/y3owk1n/neru/internal/domain/parity"
)

// Why a config option's platform column is narrower than every platform.
//
// Each note is worded as the sentence a user reads in the load-time warning and
// in the published table, so it names the gap rather than the code that has it.
const (
	noteScreenShareHide = "hiding the overlay from a screen share is an NSWindow sharing level " +
		"on macOS and a display affinity on Windows, with no X11 or Wayland counterpart"
	noteVisionConfidence = "Windows.Media.Ocr reports no per-word confidence, so every word " +
		"scores one there and a floor keeps everything; the Vision framework and tesseract " +
		"score each word"
	noteMacOSSurfaces = "the menu bar, the Dock, Notification Center, Stage Manager, " +
		"picture-in-picture and the screen-capture chrome are macOS surfaces with no counterpart"
	noteMissionControl = "Mission Control is a macOS concept, so the detection never fires " +
		"and the hooks never run"
	noteHintAutoRefresh = "only the darwin app watcher reports accessibility changes, so open " +
		"hints scan again only when asked"
	noteGridPrewarm = "only the darwin grid overlay prewarms its layers; the other backends " +
		"draw on demand"
)

// captureScopeOptions are the paths for capture_scope, which shadows the hints
// section per app the way strategy does, and the grid, recursive_grid and
// bisect sections, whose region starts as the scope names. They are declared
// everywhere. The option shapes the capture strategies and where a region
// mode starts, every platform has a capture backend now, and a platform with
// no focused-window source warns and starts from the screen.
var captureScopeOptions = []string{
	"hints.capture_scope",
	"hints.app_configs.capture_scope",
	"grid.capture_scope",
	"grid.app_configs.capture_scope",
	"recursive_grid.capture_scope",
	"recursive_grid.app_configs.capture_scope",
	"bisect.app_configs.capture_scope",
	"bisect.capture_scope",
	"vim.app_configs.capture_scope",
	"scroll.app_configs.capture_scope",
	"app_configs.capture_scope",
}

// darwinOnly, darwinAndLinux and darwinAndWindows are the narrow columns this
// schema uses today, named so a reader compares two options by the same words.
// A linux-only column existed for contour until macOS fed it a frame. Add one
// back the moment an option needs it rather than reaching for the nearest fit.
var (
	darwinOnly       = parity.Platforms{parity.Darwin}
	darwinAndLinux   = parity.Platforms{parity.Darwin, parity.Linux}
	darwinAndWindows = parity.Platforms{parity.Darwin, parity.Windows}
)

// PlatformSupport declares, for every option in the schema, the platforms on
// which writing it does something.
//
// It is exhaustive on purpose. Being supported everywhere is written down
// rather than inherited from a section or assumed by omission, for the reason
// newDefaultConfig() assigns a field even when the value is Go's zero. A column
// nobody wrote cannot be told from a forgotten one, and the forgotten one is
// exactly how smooth_scroll reached the schema, the validators and the
// documentation with no Linux code path
// (docs/adr/0013-parity-is-measured-in-words-not-subsystems.md).
//
// TestEveryConfigOptionDeclaresItsPlatformSupport holds it to the schema in
// both directions, so an option added without a decision here fails the build
// rather than shipping as a silent no-op.
//
// A config.Color is declared at the field rather than at its light and dark
// leaves, because that is the option a person writes, and a Color takes one
// value as readily as a table of two.
//
// The narrow columns below are the ones the tree can point at today. Each is an
// entry in the Platform Exclusives table of docs/reference/platform-support.md, or a Known
// Gaps entry naming the whole option rather than part of its behavior. A
// capability that is partly there is not a column this type can state, and
// stays a Known Gaps entry.
func PlatformSupport() parity.Declaration {
	return parity.Join(
		parity.On(parity.KindOption, darwinAndWindows, noteScreenShareHide,
			ScreenShareHideOption,
			"hooks.on_screen_share_hide",
		),

		parity.On(parity.KindOption, darwinOnly, noteMacOSSurfaces,
			"hints.include_menubar_hints",
			"hints.additional_menubar_hints_targets",
			"hints.include_dock_hints",
			"hints.include_nc_hints",
			"hints.include_stage_manager_hints",
			"hints.include_pip_hints",
			"hints.include_screen_capture_hints",
		),
		parity.On(parity.KindOption, darwinOnly, noteMissionControl,
			"hints.detect_mission_control",
			"hints.on_mission_control_activated",
			"hints.on_mission_control_deactivated",
			"hooks.on_mission_control_activated",
			"hooks.on_mission_control_deactivated",
		),

		parity.On(parity.KindOption, darwinOnly, noteHintAutoRefresh,
			"hints.auto_refresh.enabled",
			"hints.auto_refresh.min_refresh_delay_ms",
		),

		parity.On(parity.KindOption, darwinOnly, noteGridPrewarm,
			"grid.prewarm_enabled",
		),

		parity.Everywhere(parity.KindOption,
			"vim.enabled",
			"vim.capture_scope",
			"vim.ui.font_size",
			"vim.ui.font_family",
			"vim.ui.cursor_color",
			"vim.ui.selection_color",
			"vim.ui.match_color",
			"vim.ui.container_color",
			"vim.ui.status_background_color",
			"vim.ui.status_text_color",
			"vim.keymaps.normal",
			"vim.keymaps.visual",
			"mode_indicator.vim.enabled",
			"mode_indicator.vim.text",
			"mode_indicator.vim.background_color",
			"mode_indicator.vim.text_color",
			"mode_indicator.vim.border_color",
		),

		parity.On(parity.KindOption, darwinAndLinux, noteVisionConfidence,
			"hints.vision.minimum_confidence",
			"hints.vision.button_min_confidence",
			"hints.vision.generic_clickable_min_confidence",
		),
		parity.Everywhere(parity.KindOption,
			"recursive_grid.animation.enabled",
			"recursive_grid.animation.duration_ms",
		),

		parity.Everywhere(parity.KindOption,
			"monitor_select.enabled",
			"monitor_select.characters",
			"monitor_select.ui.font_size",
			"monitor_select.ui.font_family",
			"monitor_select.ui.border_radius",
			"monitor_select.ui.padding_x",
			"monitor_select.ui.padding_y",
			"monitor_select.ui.border_width",
			"monitor_select.ui.subtitle_font_size",
			"monitor_select.ui.subtitle_font_family",
			"monitor_select.ui.background_color",
			"monitor_select.ui.text_color",
			"monitor_select.ui.matched_text_color",
			"monitor_select.ui.border_color",
			"monitor_select.ui.backdrop_color",
			"monitor_select.ui.subtitle_text_color",
			"mode_indicator.monitor_select.enabled",
			"mode_indicator.monitor_select.text",
			"mode_indicator.monitor_select.background_color",
			"mode_indicator.monitor_select.text_color",
			"mode_indicator.monitor_select.border_color",
		),

		parity.Everywhere(parity.KindOption,
			"smooth_cursor.move_mouse_enabled",
			"smooth_cursor.steps",
			"smooth_cursor.max_duration",
			"smooth_cursor.duration_per_pixel",
			"smooth_cursor.relative_movement_duration",
		),

		parity.Everywhere(parity.KindOption,
			"smooth_scroll.enabled",
			"smooth_scroll.steps",
			"smooth_scroll.max_duration",
			"smooth_scroll.duration_per_pixel",
		),

		parity.Everywhere(parity.KindOption, captureScopeOptions...),
		// The vision strategy's text half runs everywhere: the Vision framework
		// on macOS, tesseract on Linux, Windows.Media.Ocr on Windows. The
		// strategy value itself carries no declaration, like contour.
		parity.Everywhere(parity.KindOption,
			"hints.vision.detect_text",
			"hints.vision.detect_rectangles",
			"hints.vision.rectangle_max_candidates",
			"hints.vision.rectangle_min_size",
			"hints.vision.rectangle_min_aspect",
			"hints.vision.rectangle_max_aspect",
			"hints.vision.request_timeout_ms",
			"hints.vision.merge_iou_threshold",
			"hints.vision.button_min_aspect",
			"hints.vision.button_max_aspect",
			"hints.vision.button_icon_max_size",
			"hints.vision.link_min_aspect",
			"hints.vision.link_max_height",
			"hints.vision.link_min_width",
			"hints.vision.image_min_size",
			"hints.vision.checkbox_max_size",
		),
		// The contour and segment detectors are pure Go and every capture
		// backend feeds them.
		parity.Everywhere(parity.KindOption,
			"hints.segment.targets",
			"hints.contour.request_timeout_ms",
			"hints.contour.edge_low_threshold",
			"hints.contour.edge_high_threshold",
			"hints.contour.min_target_width",
			"hints.contour.min_target_height",
			"hints.contour.max_target_width",
			"hints.contour.max_target_height",
			"hints.contour.flat_line_height",
			"hints.contour.container_height",
			"hints.contour.same_center_slack",
			"hints.contour.square_icon_size",
			"hints.contour.square_icon_slack",
		),
		// Unbound modifier chords reach the focused application on macOS, on
		// the Wayland evdev tap and on Windows. X11 cannot pass them through
		// at all, which is a display-server limit rather than a column, because the
		// blessed Linux stack is Wayland (Known Gaps, docs/reference/platform-support.md).
		// X11InertWords is where that limit is said.
		parity.Everywhere(parity.KindOption, passthroughOptions...),
		parity.Everywhere(parity.KindOption,
			"general.excluded_apps",
			"general.exec_shell",
			"general.exec_shell_args",
			// A PerPlatform option's entries are each read only on the
			// platform they name. A file shared across machines carries all
			// three on purpose, so none of them warns on a platform that does
			// not read it.
			"general.kb_layout_to_use.darwin",
			"general.kb_layout_to_use.linux",
			"general.kb_layout_to_use.windows",
			"general.shell.darwin",
			"general.shell.linux",
			"general.shell.windows",
			"general.primary_modifier.darwin",
			"general.primary_modifier.linux",
			"general.primary_modifier.windows",

			"theme.light.surface",
			"theme.light.accent",
			"theme.light.accent_alt",
			"theme.light.on_accent_alt",
			"theme.light.text",
			"theme.dark.surface",
			"theme.dark.accent",
			"theme.dark.accent_alt",
			"theme.dark.on_accent_alt",
			"theme.dark.text",

			"macros",
			"modes",
			"hooks.on_mode_enter",
			"hooks.on_mode_exit",
			"hooks.on_select",
			"hooks.on_app_focus",
			"hooks.on_enable",
			"hooks.on_disable",
			"hooks.on_config_reload",
			"hooks.on_scroll_invert",
			"hooks.on_cursor_save",
			"hooks.on_cursor_restore",
			"hooks.on_sticky_modifiers",
			"hooks.on_monitor_move",
			"hooks.on_screen_change",
			"hooks.on_ready",
			"hooks.on_quit",

			"hints.enabled",
			"hints.strategy",
			"hints.hint_characters",
			"hints.label_direction",
			"hints.label_alternation",
			"hints.ui.font_size",
			"hints.ui.font_family",
			"hints.ui.border_radius",
			"hints.ui.padding_x",
			"hints.ui.padding_y",
			"hints.ui.border_width",
			"hints.ui.placement",
			"hints.search_input_ui.font_size",
			"hints.search_input_ui.font_family",
			"hints.search_input_ui.border_radius",
			"hints.search_input_ui.padding_x",
			"hints.search_input_ui.padding_y",
			"hints.search_input_ui.border_width",
			"hints.search_input_ui.position",
			"hints.search_input_ui.x_offset",
			"hints.search_input_ui.y_offset",
			"hints.search_input_ui.width",
			"hints.boundary_highlight.enabled",
			"hints.boundary_highlight.border_width",
			"hints.boundary_highlight.border_radius",
			"hints.clickable_roles",
			"hints.max_depth",
			"hints.visible_check_enabled",
			"hints.app_configs.visible_check_enabled",
			"grid.app_configs.visible_check_enabled",
			"recursive_grid.app_configs.visible_check_enabled",
			"bisect.app_configs.visible_check_enabled",
			"vim.app_configs.visible_check_enabled",
			"scroll.app_configs.visible_check_enabled",
			"app_configs.visible_check_enabled",
			"hints.ignore_clickable_check",
			"hints.app_configs.ignore_clickable_check",
			"grid.app_configs.ignore_clickable_check",
			"recursive_grid.app_configs.ignore_clickable_check",
			"bisect.app_configs.ignore_clickable_check",
			"vim.app_configs.ignore_clickable_check",
			"scroll.app_configs.ignore_clickable_check",
			"app_configs.ignore_clickable_check",
			"hints.app_configs",
			"hints.app_configs.bundle_id",
			"hints.app_configs.strategy",
			"hints.app_configs.label_direction",
			"hints.app_configs.additional_clickable_roles",
			"hints.app_configs.scroll_step",
			"hints.app_configs.scroll_step_half",
			"hints.app_configs.scroll_step_full",
			"hints.app_configs.hotkeys",
			"hints.app_configs.select_with",
			"hints.select_with",

			"grid.enabled",
			"grid.characters",
			"grid.sublayer_keys",
			"grid.max_label_length",
			"grid.row_labels",
			"grid.col_labels",
			"grid.ui.font_size",
			"grid.ui.font_family",
			"grid.ui.border_width",
			"grid.live_match_update",
			"grid.hide_unmatched",
			"grid.enable_gc",
			"grid.app_configs",
			"grid.app_configs.bundle_id",
			"grid.app_configs.strategy",
			"grid.app_configs.label_direction",
			"grid.app_configs.additional_clickable_roles",
			"grid.app_configs.scroll_step",
			"grid.app_configs.scroll_step_half",
			"grid.app_configs.scroll_step_full",
			"grid.app_configs.hotkeys",
			"grid.app_configs.select_with",

			"recursive_grid.enabled",
			"recursive_grid.grid_cols",
			"recursive_grid.grid_rows",
			"recursive_grid.keys",
			"recursive_grid.ui.line_width",
			"recursive_grid.ui.font_size",
			"recursive_grid.ui.font_family",
			"recursive_grid.ui.min_font_size",
			"recursive_grid.ui.label_background",
			"recursive_grid.ui.label_background_padding_x",
			"recursive_grid.ui.label_background_padding_y",
			"recursive_grid.ui.label_background_border_radius",
			"recursive_grid.ui.label_background_border_width",
			"recursive_grid.ui.label_char",
			"recursive_grid.ui.label_autohide_multiplier",
			"recursive_grid.ui.sub_key_preview",
			"recursive_grid.ui.sub_key_preview_font_size",
			"recursive_grid.ui.sub_key_preview_autohide_multiplier",
			"recursive_grid.ui.sub_key_preview_label_char",
			"recursive_grid.min_size_width",
			"recursive_grid.min_size_height",
			"recursive_grid.max_depth",
			"recursive_grid.layers",
			"recursive_grid.layers.depth",
			"recursive_grid.layers.grid_cols",
			"recursive_grid.layers.grid_rows",
			"recursive_grid.layers.keys",
			"recursive_grid.app_configs",
			"recursive_grid.app_configs.bundle_id",
			"recursive_grid.app_configs.strategy",
			"recursive_grid.app_configs.label_direction",
			"recursive_grid.app_configs.additional_clickable_roles",
			"recursive_grid.app_configs.scroll_step",
			"recursive_grid.app_configs.scroll_step_half",
			"recursive_grid.app_configs.scroll_step_full",
			"recursive_grid.app_configs.hotkeys",
			"recursive_grid.app_configs.select_with",

			"bisect.enabled",
			"bisect.animation.enabled",
			"bisect.animation.duration_ms",
			"bisect.ui.line_width",
			"bisect.ui.font_size",
			"bisect.ui.font_family",
			"bisect.ui.min_font_size",
			"bisect.ui.label_background",
			"bisect.ui.label_background_padding_x",
			"bisect.ui.label_background_padding_y",
			"bisect.ui.label_background_border_radius",
			"bisect.ui.label_background_border_width",
			"bisect.ui.label_char",
			"bisect.ui.label_autohide_multiplier",
			"bisect.ui.sub_key_preview",
			"bisect.ui.sub_key_preview_font_size",
			"bisect.ui.sub_key_preview_autohide_multiplier",
			"bisect.ui.sub_key_preview_label_char",
			"bisect.app_configs",
			"bisect.app_configs.bundle_id",
			"bisect.app_configs.strategy",
			"bisect.app_configs.label_direction",
			"bisect.app_configs.additional_clickable_roles",
			"bisect.app_configs.scroll_step",
			"bisect.app_configs.scroll_step_half",
			"bisect.app_configs.scroll_step_full",
			"bisect.app_configs.hotkeys",
			"bisect.app_configs.select_with",
			"vim.app_configs",
			"vim.app_configs.bundle_id",
			"vim.app_configs.strategy",
			"vim.app_configs.label_direction",
			"vim.app_configs.additional_clickable_roles",
			"vim.app_configs.scroll_step",
			"vim.app_configs.scroll_step_half",
			"vim.app_configs.scroll_step_full",
			"vim.app_configs.hotkeys",
			"vim.app_configs.select_with",

			"virtual_pointer.ui.char",
			"virtual_pointer.ui.font_size",
			"virtual_pointer.ui.font_family",

			"mouse_action_indicator.enabled",
			"mouse_action_indicator.actions",
			"mouse_action_indicator.ui.size",
			"mouse_action_indicator.ui.border_width",
			"mouse_action_indicator.ui.shape",
			"mouse_action_indicator.animation.duration_ms",
			"mouse_action_indicator.animation.start_scale",
			"mouse_action_indicator.animation.end_scale",
			"mouse_action_indicator.animation.start_opacity",
			"mouse_action_indicator.animation.end_opacity",
			"mouse_action_indicator.animation.easing",

			"scroll.scroll_step",
			"scroll.scroll_step_half",
			"scroll.scroll_step_full",
			"scroll.invert_scroll",
			"scroll.app_configs",
			"scroll.app_configs.bundle_id",
			"scroll.app_configs.strategy",
			"scroll.app_configs.label_direction",
			"scroll.app_configs.additional_clickable_roles",
			"scroll.app_configs.scroll_step",
			"scroll.app_configs.scroll_step_half",
			"scroll.app_configs.scroll_step_full",
			"scroll.app_configs.hotkeys",
			"scroll.app_configs.select_with",

			"mode_indicator.scroll.enabled",
			"mode_indicator.scroll.text",
			"mode_indicator.hints.enabled",
			"mode_indicator.hints.text",
			"mode_indicator.grid.enabled",
			"mode_indicator.grid.text",
			"mode_indicator.recursive_grid.enabled",
			"mode_indicator.recursive_grid.text",
			"mode_indicator.bisect.enabled",
			"mode_indicator.bisect.text",
			"mode_indicator.ui.font_size",
			"mode_indicator.ui.font_family",
			"mode_indicator.ui.border_width",
			"mode_indicator.ui.padding_x",
			"mode_indicator.ui.padding_y",
			"mode_indicator.ui.border_radius",
			"mode_indicator.ui.indicator_x_offset",
			"mode_indicator.ui.indicator_y_offset",

			"sticky_modifiers.enabled",
			"sticky_modifiers.tap_max_duration",
			"sticky_modifiers.ui.font_size",
			"sticky_modifiers.ui.font_family",
			"sticky_modifiers.ui.border_width",
			"sticky_modifiers.ui.padding_x",
			"sticky_modifiers.ui.padding_y",
			"sticky_modifiers.ui.border_radius",
			"sticky_modifiers.ui.indicator_x_offset",
			"sticky_modifiers.ui.indicator_y_offset",

			"logging.log_level",
			"logging.log_file",
			"logging.disable_file_logging",
			"logging.max_file_size",
			"logging.max_backups",
			"logging.max_age",

			"held_repeat.enabled",
			"held_repeat.initial_delay_ms",
			"held_repeat.interval_ms",
			"held_repeat.accel_enabled",
			"held_repeat.accel_ramp_ms",
			"held_repeat.accel_max_multiplier",
			"held_repeat.accel_targets",

			"systray.enabled",

			"app_configs",
			"app_configs.bundle_id",
			"app_configs.strategy",
			"app_configs.label_direction",
			"app_configs.additional_clickable_roles",
			"app_configs.scroll_step",
			"app_configs.scroll_step_half",
			"app_configs.scroll_step_full",
			"app_configs.hotkeys",
			"app_configs.select_with",

			"hints.ui.background_color",
			"hints.ui.text_color",
			"hints.ui.matched_text_color",
			"hints.ui.border_color",
			"hints.search_input_ui.background_color",
			"hints.search_input_ui.text_color",
			"hints.search_input_ui.border_color",
			"hints.boundary_highlight.border_color",
			"hints.boundary_highlight.background_color",

			"grid.ui.background_color",
			"grid.ui.text_color",
			"grid.ui.matched_text_color",
			"grid.ui.matched_background_color",
			"grid.ui.matched_border_color",
			"grid.ui.border_color",

			"recursive_grid.ui.line_color",
			"recursive_grid.ui.highlight_color",
			"recursive_grid.ui.text_color",
			"recursive_grid.ui.label_background_color",
			"recursive_grid.ui.sub_key_preview_text_color",

			"bisect.ui.line_color",
			"bisect.ui.highlight_color",
			"bisect.ui.text_color",
			"bisect.ui.label_background_color",
			"bisect.ui.sub_key_preview_text_color",

			"virtual_pointer.ui.text_color",

			"mouse_action_indicator.ui.background_color",
			"mouse_action_indicator.ui.border_color",

			"mode_indicator.scroll.background_color",
			"mode_indicator.scroll.text_color",
			"mode_indicator.scroll.border_color",
			"mode_indicator.hints.background_color",
			"mode_indicator.hints.text_color",
			"mode_indicator.hints.border_color",
			"mode_indicator.grid.background_color",
			"mode_indicator.grid.text_color",
			"mode_indicator.grid.border_color",
			"mode_indicator.recursive_grid.background_color",
			"mode_indicator.recursive_grid.text_color",
			"mode_indicator.recursive_grid.border_color",
			"mode_indicator.bisect.background_color",
			"mode_indicator.bisect.text_color",
			"mode_indicator.bisect.border_color",
			"mode_indicator.ui.background_color",
			"mode_indicator.ui.text_color",
			"mode_indicator.ui.border_color",

			"sticky_modifiers.ui.background_color",
			"sticky_modifiers.ui.text_color",
			"sticky_modifiers.ui.border_color",
		),
	)
}

// Written is a configuration as the person who wrote it left it: the TOML paths
// their files carry, mapped to the value at each, and the steps their bindings,
// macros and hooks are written with.
//
// It is what the platform-support warning is judged against, and it is the
// user's files rather than the loaded configuration on purpose. Only what
// somebody wrote can be reported to them. The shipped scroll bindings name
// scroll_left, which injects nothing on Windows, and telling every Windows user
// about a line they never typed is noise about somebody else's bug
// (docs/reference/platform-support.md, Known Gaps).
type Written struct {
	// Options maps a TOML path to the value written at it. A non-scalar value
	// is present with an empty string. The path is what says the option was
	// written, and only a declaration about a specific value needs more.
	Options map[string]string
	// Steps are the action strings the files write, in no particular order.
	Steps []string
}

// passthroughOptions are the options that mean nothing without modifier
// passthrough, declared once so the column and the X11 limit below cannot
// disagree about which they are.
var passthroughOptions = []string{
	"general.passthrough_unbounded_keys",
	"general.passthrough_unbounded_keys_blacklist",
	"general.should_exit_after_passthrough",
}

// noteX11Passthrough is why the X11 backend cannot honor the options above. It
// is read by a user in a warning and in the doctor row, so it names the gap in
// the display server's own words.
const noteX11Passthrough = "the X11 backend cannot pass an unbound chord " +
	"through: XGrabKeyboard is all-or-nothing and XSendEvent is ignored by most " +
	"applications, so passthrough needs the Wayland evdev backend " +
	"(Known Gaps, docs/reference/platform-support.md)"

// X11InertWords reports the passthrough options a configuration writes that
// the X11 backend cannot honor.
//
// The platform column is per OS and cannot say "Linux, except X11", and
// teaching the declaration a backend axis is far too much machinery for one
// row. So the one limit finer than a column is declared beside the column, with
// the same Word shape and the same Note. The loader appends the findings to the
// ones InertWords made, which is what gets them the same warning voice and the
// same doctor row (#1613).
//
// It reads the loaded configuration for whether passthrough is on, because a
// written bool arrives as a bare path with no value (Written.Options), and a
// `passthrough_unbounded_keys = false` a user left in the file is not a promise
// this backend is failing to keep. The dependents are reported only when they
// were written, since they are inert everywhere without passthrough, which is a
// cross-field question and not this one.
func X11InertWords(cfg *Config, written Written) parity.Declaration {
	if !cfg.General.PassthroughUnboundedKeys {
		return nil
	}

	var inert parity.Declaration

	for _, name := range passthroughOptions {
		if _, wrote := written.Options[name]; !wrote {
			continue
		}

		inert = append(inert, parity.Word{
			Kind:      parity.KindOption,
			Name:      name,
			Platforms: parity.AllPlatforms,
			Note:      noteX11Passthrough,
		})
	}

	return inert
}

// InertWords reports every word a configuration writes that does nothing on the
// given platform, options first and in declaration order.
//
// It is the one reading the load-time warning, `neru doctor` and any other
// projection share, so none of them can decide differently what "this does
// nothing here" means.
func InertWords(written Written, target parity.Platform) parity.Declaration {
	return parity.Join(
		inertOptions(written.Options, target),
		inertSteps(written.Steps, target),
	)
}

// inertOptions reports the options a user wrote that do nothing on the given
// platform.
//
// A path below a declared option resolves to that option, as when a Color
// written as a table reaches its light and dark leaves, so the warning names
// the option rather than the leaf.
func inertOptions(written map[string]string, target parity.Platform) parity.Declaration {
	declaration := PlatformSupport()

	var inert parity.Declaration

	for _, word := range declaration.InertOn(target) {
		value, wrote := writtenValue(written, word.Name)
		if !wrote {
			continue
		}

		// A declaration about one value of an option says nothing about the
		// option written with any other.
		if word.Value != "" && word.Value != value {
			continue
		}

		inert = append(inert, word)
	}

	return inert
}

// writtenValue finds what the user wrote at an option's path, counting a path
// written below it, such as the light and dark leaves of a Color, as writing
// the option itself. The value it returns is the one written at the option's own
// path, empty when only a leaf below it was.
func writtenValue(written map[string]string, path string) (string, bool) {
	if value, wrote := written[path]; wrote {
		return value, true
	}

	for candidate := range written {
		if strings.HasPrefix(candidate, path+".") {
			return "", true
		}
	}

	return "", false
}

// inertSteps reports the actions and mode flags a set of steps names that do
// nothing on the given platform.
//
// A word is reported once however many steps carry it. The answer is about the
// word, and a person who bound hide_cursor to four keys has one thing to learn,
// not four.
func inertSteps(steps []string, target parity.Platform) parity.Declaration {
	declaration := parity.Join(action.PlatformSupport(), modecmd.PlatformSupport())

	var inert parity.Declaration

	seen := make(map[string]bool)

	for _, step := range steps {
		for _, written := range wordsWritten(step) {
			word, declared := declaration.Lookup(written.Kind, written.Name, written.Value)
			if !declared {
				// A value nothing declares narrows nothing, so the answer is
				// the word's own column.
				word, declared = declaration.Lookup(written.Kind, written.Name, "")
			}

			if !declared || word.Platforms.Supports(target) || seen[word.Written()] {
				continue
			}

			seen[word.Written()] = true

			inert = append(inert, word)
		}
	}

	return inert
}

// wordsWritten reads the vocabulary out of one step: the action it names, or
// the mode flags it is written with.
//
// The flags come back through the same rendering the grammar writes them with,
// so there is one answer to what a flag written with a value looks like rather
// than a second parser here that could disagree with it.
//
// Only the step's own flags, and not the steps nested inside an --on-exit.
// Reading those means reading a step out of the argument list it was quoted
// into, which is the runtime's job at the moment it dispatches them, and is the
// same line ValidateModeCommands draws.
func wordsWritten(actionStr string) []parity.Word {
	tokens := SplitStepArgs(strings.TrimSpace(actionStr))
	if len(tokens) == 0 {
		return nil
	}

	if tokens[0] == action.PrefixAction && len(tokens) > 1 {
		return []parity.Word{{Kind: parity.KindAction, Name: tokens[1]}}
	}

	mode, args, isModeCommand := parseModeCommand(actionStr)
	if !isModeCommand {
		return nil
	}

	activation, parseErr := modecmd.Parse(mode, args)
	if parseErr != nil {
		return nil
	}

	var words []parity.Word

	for _, descriptor := range modecmd.All() {
		for _, rendered := range descriptor.Render(activation) {
			name, value, _ := strings.Cut(strings.TrimPrefix(rendered, "--"), "=")

			words = append(words, parity.Word{
				Kind:  parity.KindModeFlag,
				Name:  name,
				Value: value,
			})
		}
	}

	return words
}
