package overlay

import (
	"sync"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/grid"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/hints"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/recursivegrid"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// Style is every overlay's appearance with config and the light or dark theme
// already applied.
type Style struct {
	Hints            hints.StyleMode
	HintSearchInput  hints.SearchInputStyle
	HintSearchLayout SearchInputLayout
	Grid             grid.Style
	RecursiveGrid    recursivegrid.Style
	Bisect           recursivegrid.Style
	MonitorSelect    MonitorSelectStyle
	VirtualPointer   VirtualPointerStyle
	Vim              VimStyle
}

// SearchInputLayout is the hint search input's anchor and size from config.
// The screen it's placed on comes with each draw.
type SearchInputLayout struct {
	// Position is a `hints.search_input_ui.position` value
	// (config.SearchInputPositions), as written.
	Position string
	// Width and Height are the input's size in pixels.
	Width  int
	Height int
	// XOffset and YOffset are the configured insets from the anchor.
	XOffset int
	YOffset int
}

// VirtualPointerStyle is the virtual pointer drawn in grid and recursive grid.
type VirtualPointerStyle struct {
	FontSize   int
	FillColor  string
	Char       string
	FontFamily string
}

// StyleSource is the read-only view of the resolved Style.
type StyleSource interface {
	// Style returns the current resolved Style.
	Style() Style
}

// StyleOwner reads the resolved Style and re-resolves it on config or theme
// changes. It backs the port's ApplyConfig and RefreshStyles.
type StyleOwner interface {
	StyleSource

	// Apply re-resolves every Style from cfg and hands cfg to the render
	// components.
	Apply(cfg *config.Config)

	// Refresh re-resolves against the configuration already held.
	Refresh()
}

// ResolvedStyle reads source, or returns the zero Style for a nil source.
// Only an untyped nil is caught. StyleResolver.Style handles a nil receiver itself.
func ResolvedStyle(source StyleSource) Style {
	if source == nil {
		return Style{}
	}

	return source.Style()
}

// StyleResolver turns config and theme into a Style and pushes changes to the
// render components. It resolves on reload or theme change. Draws read the
// cached value.
type StyleResolver struct {
	manager ManagerInterface
	theme   config.ThemeProvider
	logger  *zap.Logger

	// applyMu serializes resolve plus push, so a slow Apply can't push an
	// older config than the published Style. Lock order is applyMu then mu.
	// Take no other lock while holding either.
	applyMu sync.Mutex

	mu     sync.RWMutex
	config *config.Config
	style  Style
}

// NewStyleResolver resolves cfg against the current theme. Render components
// registered later get the config on the next Apply.
func NewStyleResolver(
	manager ManagerInterface,
	cfg *config.Config,
	theme config.ThemeProvider,
	logger *zap.Logger,
) *StyleResolver {
	if logger == nil {
		logger = zap.NewNop()
	}

	resolver := &StyleResolver{
		manager: manager,
		theme:   theme,
		logger:  logger.Named("overlay_style"),
	}
	resolver.resolve(cfg)

	return resolver
}

// Style returns the latest resolved Style. A nil receiver returns the zero
// Style, since a typed nil StyleSource passes `!= nil` checks.
func (r *StyleResolver) Style() Style {
	if r == nil {
		return Style{}
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.style
}

// Apply re-resolves the Style from cfg and the live theme, then hands cfg to
// the render components so their caches rebuild on the next draw.
func (r *StyleResolver) Apply(cfg *config.Config) {
	r.applyMu.Lock()
	defer r.applyMu.Unlock()

	r.applyLocked(cfg)
}

// Refresh re-applies the held config, for theme changes. The config is read
// under applyMu so a concurrent reload can't be undone by a stale snapshot.
func (r *StyleResolver) Refresh() {
	r.applyMu.Lock()
	defer r.applyMu.Unlock()

	r.mu.RLock()
	cfg := r.config
	r.mu.RUnlock()

	r.applyLocked(cfg)
}

// applyLocked resolves and hands out the result. Caller must hold applyMu.
func (r *StyleResolver) applyLocked(cfg *config.Config) {
	style := r.resolve(cfg)
	r.push(cfg, style)
}

// resolve builds the Style and stores it. The theme provider calls the
// platform, so only the store happens under mu.
func (r *StyleResolver) resolve(cfg *config.Config) Style {
	if cfg == nil {
		cfg = config.DefaultConfig()
	}

	hintStyle := hints.BuildStyle(cfg.Hints, r.theme)

	style := Style{
		Hints:            hintStyle,
		HintSearchInput:  hints.BuildSearchInputStyle(cfg.Hints, r.theme),
		HintSearchLayout: buildSearchInputLayout(cfg.Hints.SearchInputUI),
		Grid:             grid.BuildStyle(cfg.Grid, r.theme),
		RecursiveGrid:    recursivegrid.BuildStyle(cfg.RecursiveGrid, r.theme),
		Bisect:           recursivegrid.BuildStyle(cfg.Bisect.RenderConfig(), r.theme),
		MonitorSelect:    buildMonitorSelectStyle(cfg, r.theme),
		VirtualPointer:   buildVirtualPointerStyle(cfg.VirtualPointer, r.theme),
		Vim:              buildVimStyle(cfg, hintStyle, r.theme),
	}

	r.mu.Lock()
	r.config = cfg
	r.style = style
	r.mu.Unlock()

	r.logger.Debug("Overlay style resolved")

	return style
}

// push hands cfg and the pointer look to the manager, which forwards them to
// the render components it built.
func (r *StyleResolver) push(cfg *config.Config, style Style) {
	if r.manager == nil || cfg == nil {
		return
	}

	r.manager.ConfigureComponents(cfg, pointerAppearance(style.VirtualPointer))
}

// pointerAppearance converts the pointer style for the manager. push and
// Adapter.UpdateGridPointer both use it.
func pointerAppearance(style VirtualPointerStyle) PointerAppearance {
	return PointerAppearance{
		FillColor:  style.FillColor,
		FontFamily: style.FontFamily,
		Char:       style.Char,
		FontSize:   style.FontSize,
	}
}

// buildVirtualPointerStyle resolves the virtual pointer, defaulting the size
// and character when unset.
func buildVirtualPointerStyle(
	cfg config.VirtualPointerConfig,
	theme config.ThemeProvider,
) VirtualPointerStyle {
	size := cfg.UI.FontSize
	if size < 1 {
		size = config.DefaultVirtualPointerFontSize
	}

	char := cfg.UI.Char
	if char == "" {
		char = config.DefaultVirtualPointerChar
	}

	return VirtualPointerStyle{
		FontSize: size,
		FillColor: cfg.UI.TextColor.ForTheme(
			theme,
			config.VirtualPointerTextColorLight,
			config.VirtualPointerTextColorDark,
		),
		Char: char,
		// Resolve generic aliases to an installed family (#1305).
		FontFamily: ports.ResolveFont(cfg.UI.FontFamily),
	}
}

// buildSearchInputLayout resolves the hint search input's geometry, defaulting
// width and vertical padding. Height depends only on config, so it's
// computed here.
func buildSearchInputLayout(cfg config.SearchInputUI) SearchInputLayout {
	width := cfg.Width
	if width <= 0 {
		width = config.DefaultSearchInputWidth
	}

	paddingY := cfg.PaddingY
	if paddingY < 0 {
		paddingY = max(
			config.DefaultSearchInputMinPaddingY,
			cfg.FontSize/config.DefaultSearchInputCenterDivisor,
		)
	}

	height := cfg.FontSize +
		paddingY*config.DefaultSearchInputPaddingMultiplier +
		config.DefaultSearchInputHeightPadding

	return SearchInputLayout{
		Position: cfg.Position,
		Width:    width,
		Height:   height,
		XOffset:  cfg.XOffset,
		YOffset:  cfg.YOffset,
	}
}

// buildMonitorSelectStyle resolves the monitor picker. It also reads
// General for HideOverlayInScreenShare.
func buildMonitorSelectStyle(cfg *config.Config, theme config.ThemeProvider) MonitorSelectStyle {
	uiCfg := cfg.MonitorSelect.UI

	// An unset subtitle family falls back to the label's family. Do it before
	// ResolveFont, which turns "" into the platform sans serif.
	subtitleFamily := uiCfg.SubtitleFontFamily
	if subtitleFamily == "" {
		subtitleFamily = uiCfg.FontFamily
	}

	return MonitorSelectStyle{
		FontSize:         uiCfg.FontSize,
		SubtitleFontSize: uiCfg.SubtitleFontSize,
		// Resolve generic aliases to an installed family (#1305). Weight is
		// applied at draw time.
		FontFamily:         ports.ResolveFont(uiCfg.FontFamily),
		SubtitleFontFamily: ports.ResolveFont(subtitleFamily),
		BorderRadius:       uiCfg.BorderRadius,
		PaddingX:           uiCfg.PaddingX,
		PaddingY:           uiCfg.PaddingY,
		BorderWidth:        uiCfg.BorderWidth,
		BackgroundColor: uiCfg.BackgroundColor.ForTheme(theme,
			config.MonitorSelectBackgroundColorLight,
			config.MonitorSelectBackgroundColorDark),
		TextColor: uiCfg.TextColor.ForTheme(theme,
			config.MonitorSelectTextColorLight,
			config.MonitorSelectTextColorDark),
		MatchedTextColor: uiCfg.MatchedTextColor.ForTheme(theme,
			config.MonitorSelectMatchedTextColorLight,
			config.MonitorSelectMatchedTextColorDark),
		BorderColor: uiCfg.BorderColor.ForTheme(theme,
			config.MonitorSelectBorderColorLight,
			config.MonitorSelectBorderColorDark),
		BackdropColor: uiCfg.BackdropColor.ForTheme(theme,
			config.MonitorSelectBackdropColorLight,
			config.MonitorSelectBackdropColorDark),
		SubtitleTextColor: uiCfg.SubtitleTextColor.ForTheme(theme,
			config.MonitorSelectSubtitleTextColorLight,
			config.MonitorSelectSubtitleTextColorDark),
		HideInScreenShare: cfg.General.HideOverlayInScreenShare,
	}
}

// buildVimStyle resolves the vim surface. Its colors are already themed
// (config.ResolveThemeDefaults), so ForTheme gets no fallback. Jump labels,
// the lens and the notice use the hint style. The mode chip uses theme accents.
func buildVimStyle(cfg *config.Config, hint hints.StyleMode, theme config.ThemeProvider) VimStyle {
	vimUI := cfg.Vim.UI
	palette := func(light, dark string) string {
		return (&config.Color{Light: light, Dark: dark}).ForTheme(theme, "", "")
	}
	badgeFontSize := float64(hint.FontSize())

	return VimStyle{
		FontSize:              vimUI.FontSize,
		FontFamily:            ports.ResolveFont(vimUI.FontFamily),
		CursorColor:           vimUI.CursorColor.ForTheme(theme, "", ""),
		SelectionColor:        vimUI.SelectionColor.ForTheme(theme, "", ""),
		MatchColor:            vimUI.MatchColor.ForTheme(theme, "", ""),
		ContainerColor:        vimUI.ContainerColor.ForTheme(theme, "", ""),
		StatusBackgroundColor: vimUI.StatusBackgroundColor.ForTheme(theme, "", ""),
		StatusTextColor:       vimUI.StatusTextColor.ForTheme(theme, "", ""),
		Badge: VimBadge{
			FontSize:     hint.FontSize(),
			FontFamily:   hint.FontFamily(),
			Background:   hint.BackgroundColor(),
			Text:         hint.TextColor(),
			Border:       hint.BorderColor(),
			BorderWidth:  max(hint.BorderWidth(), 0),
			PaddingX:     badge.AutoPadding(badgeFontSize, hint.PaddingX(), true),
			PaddingY:     badge.AutoPadding(badgeFontSize, hint.PaddingY(), false),
			BorderRadius: hint.BorderRadius(),
		},
		ModeColor:       palette(cfg.Theme.Light.Accent, cfg.Theme.Dark.Accent),
		VisualModeColor: palette(cfg.Theme.Light.AccentAlt, cfg.Theme.Dark.AccentAlt),
		OnModeColor:     palette(cfg.Theme.Light.OnAccentAlt, cfg.Theme.Dark.OnAccentAlt),
	}
}

var _ StyleSource = (*StyleResolver)(nil)
