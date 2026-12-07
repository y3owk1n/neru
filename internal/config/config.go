package config

import (
	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/element"
	"github.com/y3owk1n/neru/internal/domain/event"
	"github.com/y3owk1n/neru/internal/domain/keyvocab"
	"github.com/y3owk1n/neru/internal/domain/modecmd"
	"github.com/y3owk1n/neru/internal/domain/parity"
)

// Semantic roles added to the clickable roles when their hints flags are on.
// They resolve to nothing on platforms without a menu bar or dock.
const (
	RoleMenuBarItem = string(element.SemanticMenubarItem)
	RoleDockItem    = string(element.SemanticDockItem)
)

// Mode names for config lookups. Same values as domain.ModeName*.
const (
	ModeNameHints         = "hints"
	ModeNameGrid          = "grid"
	ModeNameRecursiveGrid = "recursive_grid"
	ModeNameBisect        = "bisect"
	ModeNameVim           = "vim"
	ModeNameScroll        = "scroll"
	ModeNameMonitorSelect = "monitor_select"
)

// Display-form key names, from internal/domain/keyvocab.
const (
	KeyDisplaySpace     = keyvocab.KeySpace
	KeyDisplayEscape    = keyvocab.KeyEscape
	KeyDisplayBackspace = keyvocab.KeyBackspace
	KeyDisplayDown      = keyvocab.KeyDown
	KeyDisplayLeft      = keyvocab.KeyLeft
	KeyDisplayRight     = keyvocab.KeyRight
	KeyReturn           = keyvocab.KeyReturn
)

// Common action command constants.
const (
	// CmdRun runs the rest of the binding as an ordered action sequence.
	CmdRun = "run"
	// CmdMacro runs a named sequence from the [macros] table.
	CmdMacro = MacroCommand
	// OnExitFlag gives a step a mode runs after its action. Repeatable.
	OnExitFlag                     = "--" + string(modecmd.FlagOnExit)
	CmdToggleCursorFollowSelection = "toggle-cursor-follow-selection"
	CmdMoveMouseUp                 = "action move_mouse_relative --dx=0 --dy=-10"
)

// Hotkey modifier combo key names.
const (
	KeyComboShiftL = "Shift+L"
	KeyComboShiftR = "Shift+R"
	KeyComboShiftM = "Shift+M"
	KeyComboShiftI = "Shift+I"
	KeyComboShiftU = "Shift+U"
)

// Common action strings.
const (
	CmdIdle          = "idle"
	CmdLeftClick     = "action left_click"
	CmdRightClick    = "action right_click"
	CmdMiddleClick   = "action middle_click"
	CmdLeftMouseDown = "action left_click --state down"
	CmdLeftMouseUp   = "action left_click --state up"
	CmdGoTop         = "action go_top"
	CmdBackspace     = "action backspace"
	CmdReset         = "action reset"
	// CmdBisectLeft and the seven below are the bisect cuts.
	CmdBisectLeft      = "action bisect --direction=left"
	CmdBisectRight     = "action bisect --direction=right"
	CmdBisectUp        = "action bisect --direction=up"
	CmdBisectDown      = "action bisect --direction=down"
	CmdBisectUpLeft    = "action bisect --direction=up_left"
	CmdBisectUpRight   = "action bisect --direction=up_right"
	CmdBisectDownLeft  = "action bisect --direction=down_left"
	CmdBisectDownRight = "action bisect --direction=down_right"
	CmdMoveMouseDown   = "action move_mouse_relative --dx=0 --dy=10"
	CmdMoveMouseLeft   = "action move_mouse_relative --dx=-10 --dy=0"
	CmdMoveMouseRight  = "action move_mouse_relative --dx=10 --dy=0"
)

// DisabledSentinel removes a default hotkey binding in [hotkeys] or
// [<mode>.hotkeys]:
//
//	[scroll.hotkeys]
//	"j" = "__disabled__"   # removes the default "j" = "action scroll_down"
const DisabledSentinel = "__disabled__"

// OverrideSuffix turns a config file name into its override file name
// ("config.toml" becomes "config.override.toml").
const OverrideSuffix = ".override.toml"

// Config is the complete application configuration structure.
type Config struct {
	General         GeneralConfig                  `json:"general"         toml:"general"`
	Theme           ThemeConfig                    `json:"theme"           toml:"theme"`
	Hotkeys         HotkeysConfig                  `json:"hotkeys"         toml:"-"`
	Macros          map[string]StringOrStringArray `json:"macros"          toml:"macros"`
	Modes           map[string]CustomModeConfig    `json:"modes"           toml:"modes"`
	Hooks           HooksConfig                    `json:"hooks"           toml:"hooks"`
	Hints           HintsConfig                    `json:"hints"           toml:"hints"`
	Grid            GridConfig                     `json:"grid"            toml:"grid"`
	RecursiveGrid   RecursiveGridConfig            `json:"recursiveGrid"   toml:"recursive_grid"`
	Bisect          BisectConfig                   `json:"bisect"          toml:"bisect"`
	Vim             VimConfig                      `json:"vim"             toml:"vim"`
	MonitorSelect   MonitorSelectConfig            `json:"monitorSelect"   toml:"monitor_select"`
	VirtualPointer  VirtualPointerConfig           `json:"virtualPointer"  toml:"virtual_pointer"`
	MouseAction     MouseActionConfig              `json:"mouseAction"     toml:"mouse_action_indicator"`
	Scroll          ScrollConfig                   `json:"scroll"          toml:"scroll"`
	ModeIndicator   ModeIndicatorConfig            `json:"modeIndicator"   toml:"mode_indicator"`
	StickyModifiers StickyModifiersConfig          `json:"stickyModifiers" toml:"sticky_modifiers"`
	Logging         LoggingConfig                  `json:"logging"         toml:"logging"`
	SmoothCursor    SmoothCursorConfig             `json:"smoothCursor"    toml:"smooth_cursor"`
	SmoothScroll    SmoothScrollConfig             `json:"smoothScroll"    toml:"smooth_scroll"`
	HeldRepeat      HeldRepeatConfig               `json:"heldRepeat"      toml:"held_repeat"`
	Systray         SystrayConfig                  `json:"systray"         toml:"systray"`

	// AppConfigs holds per-app overrides for global hotkeys, from
	// [[app_configs]]. An entry can replace or disable (__disabled__) a global
	// binding while its app is focused.
	AppConfigs []AppConfig `json:"appConfigs" toml:"app_configs"`
}

// ThemePalette is the base palette for one appearance. Component defaults
// apply alpha to these solid colors.
type ThemePalette struct {
	Surface     string `json:"surface"     toml:"surface"`
	Accent      string `json:"accent"      toml:"accent"`
	AccentAlt   string `json:"accentAlt"   toml:"accent_alt"`
	OnAccentAlt string `json:"onAccentAlt" toml:"on_accent_alt"`
	Text        string `json:"text"        toml:"text"`
}

// ThemeConfig defines the light and dark palettes used to derive UI defaults.
type ThemeConfig struct {
	Light ThemePalette `json:"light" toml:"light"`
	Dark  ThemePalette `json:"dark"  toml:"dark"`
}

// GeneralConfig defines general application-wide settings.
type GeneralConfig struct {
	ExcludedApps                      []string              `json:"excludedApps"                      toml:"excluded_apps"`
	PassthroughUnboundedKeys          bool                  `json:"passthroughUnboundedKeys"          toml:"passthrough_unbounded_keys"`
	ShouldExitAfterPassthrough        bool                  `json:"shouldExitAfterPassthrough"        toml:"should_exit_after_passthrough"`
	PassthroughUnboundedKeysBlacklist []string              `json:"passthroughUnboundedKeysBlacklist" toml:"passthrough_unbounded_keys_blacklist"`
	HideOverlayInScreenShare          bool                  `json:"hideOverlayInScreenShare"          toml:"hide_overlay_in_screen_share"`
	KBLayoutToUse                     PerPlatform[string]   `json:"kbLayoutToUse"                     toml:"kb_layout_to_use"`
	Shell                             PerPlatform[[]string] `json:"shell"                             toml:"shell"`
	// ExecShell and ExecShellArgs are deprecated, removed in v2. When set and
	// non-empty each replaces its part of the shell command on every platform
	// (ShellCommand). Nil means unset.
	ExecShell       *string               `json:"execShell"       toml:"exec_shell,omitempty"`
	ExecShellArgs   *[]string             `json:"execShellArgs"   toml:"exec_shell_args,omitempty"`
	PrimaryModifier PrimaryModifierConfig `json:"primaryModifier" toml:"primary_modifier"`
}

// PrimaryModifierConfig names what Primary means on each platform, so one
// config can bind Cmd on macOS and Ctrl or Super elsewhere.
type PrimaryModifierConfig PerPlatform[string] //nolint:recvcheck // UnmarshalTOML needs a pointer, readers take the table by value

// ModeIndicatorUI defines the visual/appearance settings for the mode indicator.
type ModeIndicatorUI struct {
	FontSize         int    `json:"fontSize"         toml:"font_size"`
	FontFamily       string `json:"fontFamily"       toml:"font_family"`
	BackgroundColor  Color  `json:"backgroundColor"  toml:"background_color"`
	TextColor        Color  `json:"textColor"        toml:"text_color"`
	BorderColor      Color  `json:"borderColor"      toml:"border_color"`
	BorderWidth      int    `json:"borderWidth"      toml:"border_width"`
	PaddingX         int    `json:"paddingX"         toml:"padding_x"`
	PaddingY         int    `json:"paddingY"         toml:"padding_y"`
	BorderRadius     int    `json:"borderRadius"     toml:"border_radius"`
	IndicatorXOffset int    `json:"indicatorXOffset" toml:"indicator_x_offset"`
	IndicatorYOffset int    `json:"indicatorYOffset" toml:"indicator_y_offset"`
}

// ModeIndicatorModeConfig defines per-mode indicator settings. Empty Text
// hides it. Empty colors inherit from [mode_indicator.ui].
type ModeIndicatorModeConfig struct {
	Enabled         bool   `json:"enabled"         toml:"enabled"`
	Text            string `json:"text"            toml:"text"`
	BackgroundColor Color  `json:"backgroundColor" toml:"background_color"`
	TextColor       Color  `json:"textColor"       toml:"text_color"`
	BorderColor     Color  `json:"borderColor"     toml:"border_color"`
}

// ModeIndicatorConfig defines per-mode indicator visibility and appearance.
type ModeIndicatorConfig struct {
	Scroll        ModeIndicatorModeConfig `json:"scroll"        toml:"scroll"`
	Hints         ModeIndicatorModeConfig `json:"hints"         toml:"hints"`
	Grid          ModeIndicatorModeConfig `json:"grid"          toml:"grid"`
	RecursiveGrid ModeIndicatorModeConfig `json:"recursiveGrid" toml:"recursive_grid"`
	Bisect        ModeIndicatorModeConfig `json:"bisect"        toml:"bisect"`
	MonitorSelect ModeIndicatorModeConfig `json:"monitorSelect" toml:"monitor_select"`
	Vim           ModeIndicatorModeConfig `json:"vim"           toml:"vim"`
	UI            ModeIndicatorUI         `json:"ui"            toml:"ui"`
}

// StickyModifiersUI defines the visual/appearance settings for the sticky modifiers indicator.
type StickyModifiersUI struct {
	FontSize         int    `json:"fontSize"         toml:"font_size"`
	FontFamily       string `json:"fontFamily"       toml:"font_family"`
	BackgroundColor  Color  `json:"backgroundColor"  toml:"background_color"`
	TextColor        Color  `json:"textColor"        toml:"text_color"`
	BorderColor      Color  `json:"borderColor"      toml:"border_color"`
	BorderWidth      int    `json:"borderWidth"      toml:"border_width"`
	PaddingX         int    `json:"paddingX"         toml:"padding_x"`
	PaddingY         int    `json:"paddingY"         toml:"padding_y"`
	BorderRadius     int    `json:"borderRadius"     toml:"border_radius"`
	IndicatorXOffset int    `json:"indicatorXOffset" toml:"indicator_x_offset"`
	IndicatorYOffset int    `json:"indicatorYOffset" toml:"indicator_y_offset"`
}

// StickyModifiersConfig defines settings for the sticky modifiers feature.
type StickyModifiersConfig struct {
	Enabled        bool              `json:"enabled"        toml:"enabled"`
	TapMaxDuration int               `json:"tapMaxDuration" toml:"tap_max_duration"`
	UI             StickyModifiersUI `json:"ui"             toml:"ui"`
}

// AppConfig defines application-specific settings for role customization.
type AppConfig struct {
	BundleID             string                         `json:"bundleId"             toml:"bundle_id"`
	Strategy             string                         `json:"strategy"             toml:"strategy"`
	CaptureScope         string                         `json:"captureScope"         toml:"capture_scope"`
	LabelDirection       string                         `json:"labelDirection"       toml:"label_direction"`
	AdditionalClickable  []string                       `json:"additionalClickable"  toml:"additional_clickable_roles"`
	IgnoreClickableCheck *bool                          `json:"ignoreClickableCheck" toml:"ignore_clickable_check,omitempty"`
	VisibleCheckEnabled  *bool                          `json:"visibleCheckEnabled"  toml:"visible_check_enabled,omitempty"`
	ScrollStep           *int                           `json:"scrollStep"           toml:"scroll_step,omitempty"`
	ScrollStepHalf       *int                           `json:"scrollStepHalf"       toml:"scroll_step_half,omitempty"`
	ScrollStepFull       *int                           `json:"scrollStepFull"       toml:"scroll_step_full,omitempty"`
	Hotkeys              map[string]StringOrStringArray `json:"hotkeys"              toml:"hotkeys"`
	// SelectWith replaces hints' select_with entries for this app, per
	// modifier set. Only hints reads it.
	SelectWith map[string]StringOrStringArray `json:"selectWith" toml:"select_with,omitempty"`
}

// HotkeysConfig defines hotkey mappings and their associated actions.
type HotkeysConfig struct {
	// Bindings maps hotkeys to actions from [hotkeys]. A value is a string or
	// an array of strings. The loader fills it from the raw table (load.go),
	// never the struct decoder, so this and Config.Hotkeys are toml:"-".
	Bindings map[string][]string `json:"bindings" toml:"-"`
}

// ScrollConfig defines the behavior and appearance settings for scroll mode.
type ScrollConfig struct {
	ScrollStep     int `json:"scrollStep"     toml:"scroll_step"`
	ScrollStepHalf int `json:"scrollStepHalf" toml:"scroll_step_half"`
	ScrollStepFull int `json:"scrollStepFull" toml:"scroll_step_full"`

	InvertScroll bool `json:"invertScroll" toml:"invert_scroll"`

	AppConfigs []AppConfig `json:"appConfigs" toml:"app_configs"`

	Hotkeys map[string]StringOrStringArray `json:"hotkeys" toml:"-"`
}

// BisectConfig defines bisect mode: a region starting as the screen, with
// keys that keep a half or quadrant. It draws on the recursive grid surface.
type BisectConfig struct {
	Enabled bool `json:"enabled" toml:"enabled"`
	// CaptureScope is the starting region: the active screen or focused
	// window.
	CaptureScope string `json:"captureScope" toml:"capture_scope"`
	// Animation configures the transition between cuts, in the recursive
	// grid's shape with bisect's values.
	Animation RecursiveGridAnimationConfig `json:"animation" toml:"animation"`
	// UI is the region's appearance, also in the recursive grid's shape. The
	// sub-key preview options are accepted but do nothing.
	UI RecursiveGridUI `json:"ui" toml:"ui"`

	AppConfigs []AppConfig `json:"appConfigs" toml:"app_configs"`

	Hotkeys map[string]StringOrStringArray `json:"hotkeys" toml:"-"`
}

// RenderConfig returns bisect as a RecursiveGridConfig for the shared render
// component.
func (c *BisectConfig) RenderConfig() RecursiveGridConfig {
	return RecursiveGridConfig{
		Enabled:   c.Enabled,
		Animation: c.Animation,
		UI:        c.UI,
	}
}

// VimConfig defines vim mode: on-screen text navigated with vim motions,
// search and operators.
type VimConfig struct {
	Enabled bool `json:"enabled" toml:"enabled"`
	// CaptureScope is what the mode reads: the focused window or the active
	// screen.
	CaptureScope string `json:"captureScope" toml:"capture_scope"`
	UI           VimUI  `json:"ui"           toml:"ui"`

	AppConfigs []AppConfig `json:"appConfigs" toml:"app_configs"`

	// Keymaps maps keys to other keys inside vim, as vim's noremap does.
	Keymaps VimKeymaps `json:"keymaps" toml:"keymaps"`

	// Hotkeys binds keys to actions ahead of vim, which never sees them.
	// Empty by default.
	Hotkeys map[string]StringOrStringArray `json:"hotkeys" toml:"-"`
}

// VimKeymaps maps typed keys to the keys they run in normal and visual mode,
// in vim notation ("<Space>j"). Targets are never remapped, and built-in
// commands are written <Plug>(name). A mapping replaces a built-in one, and
// "<Nop>" disables the keys.
type VimKeymaps struct {
	Normal map[string]string `json:"normal" toml:"normal"`
	Visual map[string]string `json:"visual" toml:"visual"`
}

// VimUI is how vim mode draws its cursor, selection, search matches,
// container outline and status bar.
type VimUI struct {
	FontSize              int    `json:"fontSize"              toml:"font_size"`
	FontFamily            string `json:"fontFamily"            toml:"font_family"`
	CursorColor           Color  `json:"cursorColor"           toml:"cursor_color"`
	SelectionColor        Color  `json:"selectionColor"        toml:"selection_color"`
	MatchColor            Color  `json:"matchColor"            toml:"match_color"`
	ContainerColor        Color  `json:"containerColor"        toml:"container_color"`
	StatusBackgroundColor Color  `json:"statusBackgroundColor" toml:"status_background_color"`
	StatusTextColor       Color  `json:"statusTextColor"       toml:"status_text_color"`
}

// CustomModeConfig is a mode declared under [modes.<name>], entered by
// "mode <name>". It captures the keyboard and handles keys only from its
// hotkey table.
//
// Hotkeys is read from the raw decode like every mode's, merged over
// [DefaultCustomModeHotkeys]. Per-app overrides reuse AppConfig, and its
// hints and scroll fields are refused, like for grid.
type CustomModeConfig struct {
	// Indicator is the mode indicator text. Empty hides it.
	Indicator string `json:"indicator" toml:"indicator"`

	AppConfigs []AppConfig `json:"appConfigs" toml:"app_configs"`

	Hotkeys map[string]StringOrStringArray `json:"hotkeys" toml:"-"`
}

// HooksConfig holds the steps run per lifecycle event. Each key is "on_"
// plus the event name (ADR 0008).
type HooksConfig struct {
	OnModeEnter                 StringOrStringArray `json:"onModeEnter"                 toml:"on_mode_enter"`
	OnModeExit                  StringOrStringArray `json:"onModeExit"                  toml:"on_mode_exit"`
	OnSelect                    StringOrStringArray `json:"onSelect"                    toml:"on_select"`
	OnAppFocus                  StringOrStringArray `json:"onAppFocus"                  toml:"on_app_focus"`
	OnEnable                    StringOrStringArray `json:"onEnable"                    toml:"on_enable"`
	OnDisable                   StringOrStringArray `json:"onDisable"                   toml:"on_disable"`
	OnConfigReload              StringOrStringArray `json:"onConfigReload"              toml:"on_config_reload"`
	OnMissionControlActivated   StringOrStringArray `json:"onMissionControlActivated"   toml:"on_mission_control_activated"`
	OnMissionControlDeactivated StringOrStringArray `json:"onMissionControlDeactivated" toml:"on_mission_control_deactivated"`
	OnScrollInvert              StringOrStringArray `json:"onScrollInvert"              toml:"on_scroll_invert"`
	OnScreenShareHide           StringOrStringArray `json:"onScreenShareHide"           toml:"on_screen_share_hide"`
	OnCursorSave                StringOrStringArray `json:"onCursorSave"                toml:"on_cursor_save"`
	OnCursorRestore             StringOrStringArray `json:"onCursorRestore"             toml:"on_cursor_restore"`
	OnStickyModifiers           StringOrStringArray `json:"onStickyModifiers"           toml:"on_sticky_modifiers"`
	OnMonitorMove               StringOrStringArray `json:"onMonitorMove"               toml:"on_monitor_move"`
	OnScreenChange              StringOrStringArray `json:"onScreenChange"              toml:"on_screen_change"`
	OnReady                     StringOrStringArray `json:"onReady"                     toml:"on_ready"`
	OnQuit                      StringOrStringArray `json:"onQuit"                      toml:"on_quit"`
}

// Steps returns the steps the hook for name runs, and nil when none are set.
func (h HooksConfig) Steps(name event.Name) StringOrStringArray {
	switch name {
	case event.ModeEnter:
		return h.OnModeEnter
	case event.ModeExit:
		return h.OnModeExit
	case event.Select:
		return h.OnSelect
	case event.AppFocus:
		return h.OnAppFocus
	case event.Enable:
		return h.OnEnable
	case event.Disable:
		return h.OnDisable
	case event.ConfigReload:
		return h.OnConfigReload
	case event.MissionControlActivated:
		return h.OnMissionControlActivated
	case event.MissionControlDeactivated:
		return h.OnMissionControlDeactivated
	case event.ScrollInvert:
		return h.OnScrollInvert
	case event.ScreenShareHide:
		return h.OnScreenShareHide
	case event.CursorSave:
		return h.OnCursorSave
	case event.CursorRestore:
		return h.OnCursorRestore
	case event.StickyModifiers:
		return h.OnStickyModifiers
	case event.MonitorMove:
		return h.OnMonitorMove
	case event.ScreenChange:
		return h.OnScreenChange
	case event.Ready:
		return h.OnReady
	case event.Quit:
		return h.OnQuit
	}

	return nil
}

// MonitorSelectUI defines the visual/appearance settings for monitor_select mode.
type MonitorSelectUI struct {
	FontSize           int    `json:"fontSize"           toml:"font_size"`
	FontFamily         string `json:"fontFamily"         toml:"font_family"`
	BorderRadius       int    `json:"borderRadius"       toml:"border_radius"`
	PaddingX           int    `json:"paddingX"           toml:"padding_x"`
	PaddingY           int    `json:"paddingY"           toml:"padding_y"`
	BorderWidth        int    `json:"borderWidth"        toml:"border_width"`
	BackgroundColor    Color  `json:"backgroundColor"    toml:"background_color"`
	TextColor          Color  `json:"textColor"          toml:"text_color"`
	MatchedTextColor   Color  `json:"matchedTextColor"   toml:"matched_text_color"`
	BorderColor        Color  `json:"borderColor"        toml:"border_color"`
	BackdropColor      Color  `json:"backdropColor"      toml:"backdrop_color"`
	SubtitleFontSize   int    `json:"subtitleFontSize"   toml:"subtitle_font_size"`
	SubtitleFontFamily string `json:"subtitleFontFamily" toml:"subtitle_font_family"`
	SubtitleTextColor  Color  `json:"subtitleTextColor"  toml:"subtitle_text_color"`
}

// MonitorSelectConfig defines behavior and appearance settings for monitor_select mode.
type MonitorSelectConfig struct {
	Enabled    bool                           `json:"enabled"    toml:"enabled"`
	Characters string                         `json:"characters" toml:"characters"`
	UI         MonitorSelectUI                `json:"ui"         toml:"ui"`
	Hotkeys    map[string]StringOrStringArray `json:"hotkeys"    toml:"-"`
}

// HintsUI defines the visual/appearance settings for hints mode.
type HintsUI struct {
	FontSize         int    `json:"fontSize"         toml:"font_size"`
	FontFamily       string `json:"fontFamily"       toml:"font_family"`
	BorderRadius     int    `json:"borderRadius"     toml:"border_radius"`
	PaddingX         int    `json:"paddingX"         toml:"padding_x"`
	PaddingY         int    `json:"paddingY"         toml:"padding_y"`
	BorderWidth      int    `json:"borderWidth"      toml:"border_width"`
	Placement        string `json:"placement"        toml:"placement"`
	BackgroundColor  Color  `json:"backgroundColor"  toml:"background_color"`
	TextColor        Color  `json:"textColor"        toml:"text_color"`
	MatchedTextColor Color  `json:"matchedTextColor" toml:"matched_text_color"`
	BorderColor      Color  `json:"borderColor"      toml:"border_color"`
}

// BoundaryHighlightUI defines the optional target boundary highlight for hints mode.
type BoundaryHighlightUI struct {
	Enabled         bool  `json:"enabled"         toml:"enabled"`
	BorderWidth     int   `json:"borderWidth"     toml:"border_width"`
	BorderRadius    int   `json:"borderRadius"    toml:"border_radius"`
	BorderColor     Color `json:"borderColor"     toml:"border_color"`
	BackgroundColor Color `json:"backgroundColor" toml:"background_color"`
}

// SearchInputUI defines the visual/appearance settings for hints text search.
type SearchInputUI struct {
	FontSize        int    `json:"fontSize"        toml:"font_size"`
	FontFamily      string `json:"fontFamily"      toml:"font_family"`
	BorderRadius    int    `json:"borderRadius"    toml:"border_radius"`
	PaddingX        int    `json:"paddingX"        toml:"padding_x"`
	PaddingY        int    `json:"paddingY"        toml:"padding_y"`
	BorderWidth     int    `json:"borderWidth"     toml:"border_width"`
	Position        string `json:"position"        toml:"position"`
	XOffset         int    `json:"xOffset"         toml:"x_offset"`
	YOffset         int    `json:"yOffset"         toml:"y_offset"`
	Width           int    `json:"width"           toml:"width"`
	BackgroundColor Color  `json:"backgroundColor" toml:"background_color"`
	TextColor       Color  `json:"textColor"       toml:"text_color"`
	BorderColor     Color  `json:"borderColor"     toml:"border_color"`
}

// HintsVisionConfig defines tunable settings for vision-based hint detection.
type HintsVisionConfig struct {
	DetectText             bool    `json:"detectText"             toml:"detect_text"`
	DetectRectangles       bool    `json:"detectRectangles"       toml:"detect_rectangles"`
	RequestTimeoutMS       int     `json:"requestTimeoutMs"       toml:"request_timeout_ms"`
	MinimumConfidence      float64 `json:"minimumConfidence"      toml:"minimum_confidence"`
	MergeIOUThreshold      float64 `json:"mergeIouThreshold"      toml:"merge_iou_threshold"`
	RectangleMaxCandidates int     `json:"rectangleMaxCandidates" toml:"rectangle_max_candidates"`
	RectangleMinSize       float64 `json:"rectangleMinSize"       toml:"rectangle_min_size"`
	RectangleMinAspect     float64 `json:"rectangleMinAspect"     toml:"rectangle_min_aspect"`
	RectangleMaxAspect     float64 `json:"rectangleMaxAspect"     toml:"rectangle_max_aspect"`

	ButtonMinConfidence           float64 `json:"buttonMinConfidence"           toml:"button_min_confidence"`
	ButtonMinAspect               float64 `json:"buttonMinAspect"               toml:"button_min_aspect"`
	ButtonMaxAspect               float64 `json:"buttonMaxAspect"               toml:"button_max_aspect"`
	ButtonIconMaxSize             int     `json:"buttonIconMaxSize"             toml:"button_icon_max_size"`
	LinkMinAspect                 float64 `json:"linkMinAspect"                 toml:"link_min_aspect"`
	LinkMaxHeight                 int     `json:"linkMaxHeight"                 toml:"link_max_height"`
	LinkMinWidth                  int     `json:"linkMinWidth"                  toml:"link_min_width"`
	ImageMinSize                  int     `json:"imageMinSize"                  toml:"image_min_size"`
	CheckboxMaxSize               int     `json:"checkboxMaxSize"               toml:"checkbox_max_size"`
	GenericClickableMinConfidence float64 `json:"genericClickableMinConfidence" toml:"generic_clickable_min_confidence"`
}

// HintsContourConfig tunes the contour strategy. Defaults come from wl-kbptr.
// Sizes are logical pixels. Edge thresholds are Sobel magnitudes on 0..255
// luma.
type HintsContourConfig struct {
	RequestTimeoutMS  int     `json:"requestTimeoutMs"  toml:"request_timeout_ms"`
	EdgeLowThreshold  int     `json:"edgeLowThreshold"  toml:"edge_low_threshold"`
	EdgeHighThreshold int     `json:"edgeHighThreshold" toml:"edge_high_threshold"`
	MinTargetWidth    float64 `json:"minTargetWidth"    toml:"min_target_width"`
	MinTargetHeight   float64 `json:"minTargetHeight"   toml:"min_target_height"`
	MaxTargetWidth    float64 `json:"maxTargetWidth"    toml:"max_target_width"`
	MaxTargetHeight   float64 `json:"maxTargetHeight"   toml:"max_target_height"`
	FlatLineHeight    float64 `json:"flatLineHeight"    toml:"flat_line_height"`
	ContainerHeight   float64 `json:"containerHeight"   toml:"container_height"`
	SameCenterSlack   float64 `json:"sameCenterSlack"   toml:"same_center_slack"`
	SquareIconSize    float64 `json:"squareIconSize"    toml:"square_icon_size"`
	SquareIconSlack   float64 `json:"squareIconSlack"   toml:"square_icon_slack"`
}

// HintsSegmentConfig defines settings for the segment strategy.
type HintsSegmentConfig struct {
	Targets string `json:"targets" toml:"targets"`
}

// HintsConfig defines the visual and behavioral settings for hints mode.
type HintsConfig struct {
	Enabled           bool                `json:"enabled"           toml:"enabled"`
	Strategy          string              `json:"strategy"          toml:"strategy"`
	CaptureScope      string              `json:"captureScope"      toml:"capture_scope"`
	HintCharacters    string              `json:"hintCharacters"    toml:"hint_characters"`
	LabelDirection    string              `json:"labelDirection"    toml:"label_direction"`
	LabelAlternation  string              `json:"labelAlternation"  toml:"label_alternation"`
	MaxDepth          int                 `json:"maxDepth"          toml:"max_depth"`
	UI                HintsUI             `json:"ui"                toml:"ui"`
	SearchInputUI     SearchInputUI       `json:"searchInputUi"     toml:"search_input_ui"`
	BoundaryHighlight BoundaryHighlightUI `json:"boundaryHighlight" toml:"boundary_highlight"`
	Vision            HintsVisionConfig   `json:"vision"            toml:"vision"`
	Contour           HintsContourConfig  `json:"contour"           toml:"contour"`
	Segment           HintsSegmentConfig  `json:"segment"           toml:"segment"`
	AutoRefresh       HintsAutoRefresh    `json:"autoRefresh"       toml:"auto_refresh"`

	IncludeMenubarHints           bool                `json:"includeMenubarHints"           toml:"include_menubar_hints"`
	AdditionalMenubarHintsTargets []string            `json:"additionalMenubarHintsTargets" toml:"additional_menubar_hints_targets"`
	IncludeDockHints              bool                `json:"includeDockHints"              toml:"include_dock_hints"`
	IncludeNCHints                bool                `json:"includeNcHints"                toml:"include_nc_hints"`
	IncludeStageManagerHints      bool                `json:"includeStageManagerHints"      toml:"include_stage_manager_hints"`
	IncludePIPHints               bool                `json:"includePipHints"               toml:"include_pip_hints"`
	IncludeScreenCaptureHints     bool                `json:"includeScreenCaptureHints"     toml:"include_screen_capture_hints"`
	DetectMissionControl          bool                `json:"detectMissionControl"          toml:"detect_mission_control"`
	OnMissionControlActivated     StringOrStringArray `json:"onMissionControlActivated"     toml:"on_mission_control_activated"`
	OnMissionControlDeactivated   StringOrStringArray `json:"onMissionControlDeactivated"   toml:"on_mission_control_deactivated"`

	ClickableRoles       []string `json:"clickableRoles"       toml:"clickable_roles"`
	IgnoreClickableCheck bool     `json:"ignoreClickableCheck" toml:"ignore_clickable_check"`
	VisibleCheckEnabled  bool     `json:"visibleCheckEnabled"  toml:"visible_check_enabled"`

	AppConfigs []AppConfig `json:"appConfigs" toml:"app_configs"`

	// SelectWith maps a held modifier set ("shift", "cmd+shift") to steps
	// that replace --action when a label is completed with exactly those
	// modifiers.
	SelectWith map[string]StringOrStringArray `json:"selectWith" toml:"select_with"`

	Hotkeys map[string]StringOrStringArray `json:"hotkeys" toml:"-"`
}

// HintsAutoRefresh makes open hints rescan when the focused app's
// accessibility events report a UI change.
type HintsAutoRefresh struct {
	Enabled bool `json:"enabled" toml:"enabled"`
}

// GridUI defines the visual/appearance settings for grid mode.
type GridUI struct {
	FontSize    int    `json:"fontSize"    toml:"font_size"`
	FontFamily  string `json:"fontFamily"  toml:"font_family"`
	BorderWidth int    `json:"borderWidth" toml:"border_width"`

	BackgroundColor        Color `json:"backgroundColor"        toml:"background_color"`
	TextColor              Color `json:"textColor"              toml:"text_color"`
	MatchedTextColor       Color `json:"matchedTextColor"       toml:"matched_text_color"`
	MatchedBackgroundColor Color `json:"matchedBackgroundColor" toml:"matched_background_color"`
	MatchedBorderColor     Color `json:"matchedBorderColor"     toml:"matched_border_color"`
	BorderColor            Color `json:"borderColor"            toml:"border_color"`
}

// GridConfig defines the visual and behavioral settings for grid mode.
type GridConfig struct {
	Enabled bool `json:"enabled" toml:"enabled"`
	// CaptureScope is the region the grid covers: the active screen or the
	// focused window.
	CaptureScope   string `json:"captureScope"   toml:"capture_scope"`
	Characters     string `json:"characters"     toml:"characters"`
	SublayerKeys   string `json:"sublayerKeys"   toml:"sublayer_keys"`
	MaxLabelLength int    `json:"maxLabelLength" toml:"max_label_length"`
	// Optional row and column labels. Empty infers them from characters.
	RowLabels       string `json:"rowLabels"       toml:"row_labels"`
	ColLabels       string `json:"colLabels"       toml:"col_labels"`
	UI              GridUI `json:"ui"              toml:"ui"`
	LiveMatchUpdate bool   `json:"liveMatchUpdate" toml:"live_match_update"`
	HideUnmatched   bool   `json:"hideUnmatched"   toml:"hide_unmatched"`
	PrewarmEnabled  bool   `json:"prewarmEnabled"  toml:"prewarm_enabled"`
	EnableGC        bool   `json:"enableGc"        toml:"enable_gc"`

	AppConfigs []AppConfig `json:"appConfigs" toml:"app_configs"`

	Hotkeys map[string]StringOrStringArray `json:"hotkeys" toml:"-"`
}

// RecursiveGridUI defines the visual/appearance settings for recursive-grid mode.
type RecursiveGridUI struct {
	LineColor                       Color   `json:"lineColor"                       toml:"line_color"`
	LineWidth                       int     `json:"lineWidth"                       toml:"line_width"`
	HighlightColor                  Color   `json:"highlightColor"                  toml:"highlight_color"`
	TextColor                       Color   `json:"textColor"                       toml:"text_color"`
	FontSize                        int     `json:"fontSize"                        toml:"font_size"`
	FontFamily                      string  `json:"fontFamily"                      toml:"font_family"`
	MinFontSize                     int     `json:"minFontSize"                     toml:"min_font_size"`
	LabelBackground                 bool    `json:"labelBackground"                 toml:"label_background"`
	LabelBackgroundColor            Color   `json:"labelBackgroundColor"            toml:"label_background_color"`
	LabelBackgroundPaddingX         int     `json:"labelBackgroundPaddingX"         toml:"label_background_padding_x"`
	LabelBackgroundPaddingY         int     `json:"labelBackgroundPaddingY"         toml:"label_background_padding_y"`
	LabelBackgroundBorderRadius     int     `json:"labelBackgroundBorderRadius"     toml:"label_background_border_radius"`
	LabelBackgroundBorderWidth      int     `json:"labelBackgroundBorderWidth"      toml:"label_background_border_width"`
	LabelChar                       string  `json:"labelChar"                       toml:"label_char"`
	LabelAutohideMultiplier         float64 `json:"labelAutohideMultiplier"         toml:"label_autohide_multiplier"`
	SubKeyPreview                   bool    `json:"subKeyPreview"                   toml:"sub_key_preview"`
	SubKeyPreviewFontSize           int     `json:"subKeyPreviewFontSize"           toml:"sub_key_preview_font_size"`
	SubKeyPreviewAutohideMultiplier float64 `json:"subKeyPreviewAutohideMultiplier" toml:"sub_key_preview_autohide_multiplier"`
	SubKeyPreviewTextColor          Color   `json:"subKeyPreviewTextColor"          toml:"sub_key_preview_text_color"`
	SubKeyPreviewLabelChar          string  `json:"subKeyPreviewLabelChar"          toml:"sub_key_preview_label_char"`
}

// RecursiveGridLayerConfig overrides the recursive grid at one depth.
// Unlisted depths use the top-level GridCols, GridRows and Keys.
type RecursiveGridLayerConfig struct {
	Depth    int    `json:"depth"    toml:"depth"`
	GridCols int    `json:"gridCols" toml:"grid_cols"`
	GridRows int    `json:"gridRows" toml:"grid_rows"`
	Keys     string `json:"keys"     toml:"keys"`
}

// RecursiveGridAnimationConfig defines native recursive-grid animation settings.
type RecursiveGridAnimationConfig struct {
	Enabled    bool `json:"enabled"    toml:"enabled"`
	DurationMS int  `json:"durationMs" toml:"duration_ms"`
}

// RecursiveGridConfig defines the visual and behavioral settings for recursive-grid mode.
type RecursiveGridConfig struct {
	Enabled bool `json:"enabled" toml:"enabled"`
	// CaptureScope is the region the first level covers: the active screen or
	// the focused window.
	CaptureScope string `json:"captureScope" toml:"capture_scope"`
	// Animation configures the native depth transition, where supported.
	Animation RecursiveGridAnimationConfig `json:"animation" toml:"animation"`
	// Columns and rows, 3x3 by default.
	GridCols int `json:"gridCols" toml:"grid_cols"`
	GridRows int `json:"gridRows" toml:"grid_rows"`
	// One key per cell, row by row (rtyfghvbn by default).
	Keys string          `json:"keys" toml:"keys"`
	UI   RecursiveGridUI `json:"ui"   toml:"ui"`
	// Behavior
	MinSizeWidth  int `json:"minSizeWidth"  toml:"min_size_width"`  // Default: 1
	MinSizeHeight int `json:"minSizeHeight" toml:"min_size_height"` // Default: 1
	MaxDepth      int `json:"maxDepth"      toml:"max_depth"`       // Default: 10
	// Per-depth overrides. Unlisted depths use the top-level values.
	Layers []RecursiveGridLayerConfig `json:"layers" toml:"layers"`

	AppConfigs []AppConfig `json:"appConfigs" toml:"app_configs"`

	Hotkeys map[string]StringOrStringArray `json:"hotkeys" toml:"-"`
}

// VirtualPointerUI defines the visual settings for the character-based virtual pointer.
type VirtualPointerUI struct {
	Char       string `json:"char"       toml:"char"`
	FontSize   int    `json:"fontSize"   toml:"font_size"`
	FontFamily string `json:"fontFamily" toml:"font_family"`
	TextColor  Color  `json:"textColor"  toml:"text_color"`
}

// VirtualPointerConfig styles the standalone pointer drawn when the system
// cursor is hidden, plus the in-frame grid and recursive-grid indicators.
type VirtualPointerConfig struct {
	UI VirtualPointerUI `json:"ui" toml:"ui"`
}

// MouseActionUI defines the visual settings for mouse action indicators.
type MouseActionUI struct {
	Size            int    `json:"size"            toml:"size"`
	BorderWidth     int    `json:"borderWidth"     toml:"border_width"`
	BackgroundColor Color  `json:"backgroundColor" toml:"background_color"`
	BorderColor     Color  `json:"borderColor"     toml:"border_color"`
	Shape           string `json:"shape"           toml:"shape"`
}

// MouseActionAnimation defines animation settings for mouse action indicators.
type MouseActionAnimation struct {
	DurationMS   int     `json:"durationMs"   toml:"duration_ms"`
	StartScale   float64 `json:"startScale"   toml:"start_scale"`
	EndScale     float64 `json:"endScale"     toml:"end_scale"`
	StartOpacity float64 `json:"startOpacity" toml:"start_opacity"`
	EndOpacity   float64 `json:"endOpacity"   toml:"end_opacity"`
	Easing       string  `json:"easing"       toml:"easing"`
}

// MouseActionConfig defines settings for transient mouse action indicators.
type MouseActionConfig struct {
	Enabled   bool                 `json:"enabled"   toml:"enabled"`
	Actions   []string             `json:"actions"   toml:"actions"`
	UI        MouseActionUI        `json:"ui"        toml:"ui"`
	Animation MouseActionAnimation `json:"animation" toml:"animation"`
}

// AllKeysIncludingLayers returns every unique key from the top level and all
// layers, for conflict validation.
func (c *RecursiveGridConfig) AllKeysIncludingLayers() string {
	seen := make(map[rune]bool)

	var result []rune
	for _, r := range c.Keys {
		if !seen[r] {
			seen[r] = true
			result = append(result, r)
		}
	}

	for _, layer := range c.Layers {
		for _, r := range layer.Keys {
			if !seen[r] {
				seen[r] = true
				result = append(result, r)
			}
		}
	}

	return string(result)
}

// LoggingConfig defines the logging behavior and file management settings.
type LoggingConfig struct {
	LogLevel string `json:"logLevel" toml:"log_level"`
	LogFile  string `json:"logFile"  toml:"log_file"`

	// Log rotation and file logging control.
	DisableFileLogging bool `json:"disableFileLogging" toml:"disable_file_logging"`
	MaxFileSize        int  `json:"maxFileSize"        toml:"max_file_size"` // Size in MB
	MaxBackups         int  `json:"maxBackups"         toml:"max_backups"`   // Maximum number of old log files to retain
	MaxAge             int  `json:"maxAge"             toml:"max_age"`       // Maximum number of days to retain old log files
}

// SmoothCursorConfig defines smooth cursor movement.
//
// RelativeMovementDuration is a fixed duration for relative moves like
// move_mouse_relative, which arrive as small rapid deltas under key repeat.
// Distance-based timing would give them all the same speed.
type SmoothCursorConfig struct {
	MoveMouseEnabled         bool    `json:"moveMouseEnabled"         toml:"move_mouse_enabled"`
	Steps                    int     `json:"steps"                    toml:"steps"`
	MaxDuration              int     `json:"maxDuration"              toml:"max_duration"`               // Max animation duration in ms
	DurationPerPixel         float64 `json:"durationPerPixel"         toml:"duration_per_pixel"`         // Ms per pixel for adaptive duration
	RelativeMovementDuration int     `json:"relativeMovementDuration" toml:"relative_movement_duration"` // Fixed duration per relative move in ms
}

// SmoothScrollConfig defines smooth scroll animation settings.
type SmoothScrollConfig struct {
	Enabled          bool    `json:"enabled"          toml:"enabled"`
	Steps            int     `json:"steps"            toml:"steps"`
	MaxDuration      int     `json:"maxDuration"      toml:"max_duration"`
	DurationPerPixel float64 `json:"durationPerPixel" toml:"duration_per_pixel"`
}

// HeldRepeatConfig defines held-key repeat settings for scroll, page, and mouse-move actions.
type HeldRepeatConfig struct {
	Enabled            bool     `json:"enabled"            toml:"enabled"`              // Master toggle for held-key repeat
	InitialDelay       int      `json:"initialDelay"       toml:"initial_delay_ms"`     // Delay before first repeat fires (ms)
	Interval           int      `json:"interval"           toml:"interval_ms"`          // Interval between subsequent repeats (ms)
	AccelEnabled       bool     `json:"accelEnabled"       toml:"accel_enabled"`        // Ramp the glide's speed up the longer the key stays held
	AccelRampMs        int      `json:"accelRampMs"        toml:"accel_ramp_ms"`        // Hold time to reach accel_max_multiplier (ms)
	AccelMaxMultiplier float64  `json:"accelMaxMultiplier" toml:"accel_max_multiplier"` // Speed multiplier at full ramp
	AccelTargets       []string `json:"accelTargets"       toml:"accel_targets"`        // Action names eligible for acceleration
}

// SystrayConfig defines system tray settings.
type SystrayConfig struct {
	Enabled bool `json:"enabled" toml:"enabled"`
}

// LoadResult contains the result of loading a configuration file.
type LoadResult struct {
	Config          *Config
	ValidationError error
	ConfigPath      string

	// Written is Config with all layers merged but no derived values. A
	// resolved value looks user-written, so re-deriving after a source option
	// changes must start here. `neru config set` uses it.
	Written *Config

	// Warnings are parts of the loaded config that won't do what they say.
	// The config still loads. A ValidationError falls back to defaults, so
	// Warnings is empty when it's set.
	Warnings []string

	// Inert are the words the user wrote that do nothing on this platform
	// ([InertWords]) or display backend ([X11InertWords]), with their column
	// and reason, for `neru doctor` (ADR 0013).
	Inert parity.Declaration
}

// ModeEnabled reports whether modeName can be entered. Scroll, idle and
// declared modes have no switch and are always enabled.
func (c *Config) ModeEnabled(modeName string) bool {
	section, builtIn := c.modeSection(modeName)
	if !builtIn || section.Enabled == nil {
		return true
	}

	return *section.Enabled
}

func (c *Config) baseHotkeysForMode(modeName string) map[string]StringOrStringArray {
	if section, builtIn := c.modeSection(modeName); builtIn {
		return *section.Hotkeys
	}

	// Not built in, so declared or unknown. Unknown gives a nil table.
	return c.Modes[modeName].Hotkeys
}

// LabelDirectionForApp returns the label direction for bundleID after app
// overrides, defaulting to "normal".
func (c *HintsConfig) LabelDirectionForApp(bundleID string) string {
	dir := c.MergedForApp(bundleID).LabelDirection
	if dir == "" {
		return domain.LabelDirectionNormal
	}

	return dir
}

// IsAllLetters checks if a string contains only letters (a-z, A-Z).
func IsAllLetters(keyStr string) bool {
	for _, r := range keyStr {
		if r < 'a' || r > 'z' {
			if r < 'A' || r > 'Z' {
				return false
			}
		}
	}

	return len(keyStr) > 0
}
