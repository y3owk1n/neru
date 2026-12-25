package overlay_test

import (
	"context"
	"image"
	"sync"
	"sync/atomic"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
	"github.com/y3owk1n/neru/v2/internal/domain/hint"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// countingTheme counts each time Style resolution asks for the system
// appearance, the only outside sign that resolution ran.
type countingTheme struct {
	dark  atomic.Bool
	reads atomic.Int64
}

func (t *countingTheme) IsDarkMode() bool {
	t.reads.Add(1)

	return t.dark.Load()
}

func TestStyleResolver_PerChangeNotDraw(t *testing.T) {
	t.Parallel()

	theme := &countingTheme{}
	cfg := config.DefaultConfig()
	manager := &headlessManager{}

	resolver := overlay.NewStyleResolver(manager, cfg, theme, zap.NewNop())
	adapter := overlay.NewAdapter(manager, resolver, zap.NewNop())

	target, elementErr := element.NewElement("e1", image.Rect(0, 0, 10, 10), "button")
	if elementErr != nil {
		t.Fatalf("NewElement() error = %v", elementErr)
	}

	drawn, hintErr := hint.NewHint("A", target, image.Pt(0, 0))
	if hintErr != nil {
		t.Fatalf("NewHint() error = %v", hintErr)
	}

	hints := []*hint.Interface{drawn}

	readsAfterConstruction := theme.reads.Load()
	if readsAfterConstruction == 0 {
		t.Fatal("constructing the resolver never consulted the theme")
	}

	frame := ports.HintsFrame{Screen: image.Rect(0, 0, 100, 100), Hints: hints}

	for range 10 {
		_ = resolver.Style()

		showErr := adapter.ShowFrame(context.Background(), frame)
		if showErr != nil {
			t.Fatalf("ShowFrame() error = %v", showErr)
		}
	}

	if got := theme.reads.Load(); got != readsAfterConstruction {
		t.Errorf(
			"theme reads after 10 draws = %d, want %d: Style is being resolved per draw",
			got,
			readsAfterConstruction,
		)
	}

	resolver.Apply(cfg)

	if got := theme.reads.Load(); got <= readsAfterConstruction {
		t.Errorf(
			"theme reads after a config change = %d, want more than %d: the config change resolved nothing",
			got,
			readsAfterConstruction,
		)
	}

	readsAfterApply := theme.reads.Load()

	resolver.Refresh()

	if got := theme.reads.Load(); got <= readsAfterApply {
		t.Errorf(
			"theme reads after a theme change = %d, want more than %d: the theme change resolved nothing",
			got,
			readsAfterApply,
		)
	}
}

func TestStyleResolver_RefreshNewTheme(t *testing.T) {
	t.Parallel()

	theme := &countingTheme{}
	cfg := config.DefaultConfig()

	resolver := overlay.NewStyleResolver(&headlessManager{}, cfg, theme, zap.NewNop())

	light := resolver.Style()

	theme.dark.Store(true)

	if got := resolver.Style().Hints.TextColor(); got != light.Hints.TextColor() {
		t.Fatalf(
			"Style changed before Refresh: %q, want the cached %q",
			got,
			light.Hints.TextColor(),
		)
	}

	resolver.Refresh()

	dark := resolver.Style()

	if dark.Hints.TextColor() == light.Hints.TextColor() {
		t.Errorf("hints text color = %q in both themes", dark.Hints.TextColor())
	}

	if dark.Grid.TextColor() == light.Grid.TextColor() {
		t.Errorf("grid text color = %q in both themes", dark.Grid.TextColor())
	}

	if dark.RecursiveGrid.TextColor() == light.RecursiveGrid.TextColor() {
		t.Errorf("recursive-grid text color = %q in both themes", dark.RecursiveGrid.TextColor())
	}

	if dark.MonitorSelect.TextColor == light.MonitorSelect.TextColor {
		t.Errorf("monitor-select text color = %q in both themes", dark.MonitorSelect.TextColor)
	}

	if dark.HintSearchInput.TextColor() == light.HintSearchInput.TextColor() {
		t.Errorf(
			"hint search input text color = %q in both themes",
			dark.HintSearchInput.TextColor(),
		)
	}

	if dark.VirtualPointer.FillColor == light.VirtualPointer.FillColor {
		t.Errorf("virtual pointer fill color = %q in both themes", dark.VirtualPointer.FillColor)
	}
}

func TestStyleResolver_ZeroValueTheme(t *testing.T) {
	t.Parallel()

	resolver := overlay.NewStyleResolver(nil, nil, nil, nil)

	if resolver.Style().Hints.TextColor() == "" {
		t.Error("Style() resolved no hints text color from the default config")
	}

	resolver.Refresh()

	if resolver.Style().Grid.TextColor() == "" {
		t.Error("Refresh() left no grid text color resolved")
	}
}

// styleTestManager records the config notifications it gets.
type styleTestManager struct {
	headlessManager

	mu       sync.Mutex
	pointers []overlay.PointerAppearance
	sizes    []int
}

func (m *styleTestManager) ConfigureComponents(
	cfg *config.Config,
	pointer overlay.PointerAppearance,
) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.pointers = append(m.pointers, pointer)
	m.sizes = append(m.sizes, cfg.Hints.UI.FontSize)
}

func (m *styleTestManager) notifications() ([]overlay.PointerAppearance, []int) {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([]overlay.PointerAppearance(nil), m.pointers...),
		append([]int(nil), m.sizes...)
}

func TestStyleResolver_ApplyNotifiesOnce(t *testing.T) {
	t.Parallel()

	cfg := config.DefaultConfig()
	cfg.Hints.UI.FontSize = 11

	manager := &styleTestManager{}
	resolver := overlay.NewStyleResolver(manager, cfg, &countingTheme{}, zap.NewNop())

	if pointers, _ := manager.notifications(); len(pointers) != 0 {
		t.Fatalf("constructing the resolver notified %d times, want 0", len(pointers))
	}

	reloaded := config.DefaultConfig()
	reloaded.Hints.UI.FontSize = 33

	resolver.Apply(reloaded)

	pointers, sizes := manager.notifications()
	if len(pointers) != 1 {
		t.Fatalf("a config reload notified %d times, want 1", len(pointers))
	}

	if sizes[0] != 33 {
		t.Errorf("notified hints font size = %d, want the reloaded 33", sizes[0])
	}

	if pointers[0].FillColor != resolver.Style().VirtualPointer.FillColor {
		t.Errorf(
			"notified virtual pointer fill = %q, want the resolved %q",
			pointers[0].FillColor,
			resolver.Style().VirtualPointer.FillColor,
		)
	}

	resolver.Refresh()

	pointers, sizes = manager.notifications()
	if len(pointers) != 2 {
		t.Fatalf("a theme change notified %d times in total, want 2", len(pointers))
	}

	// A theme change passes on the resolver's current config.
	if sizes[1] != 33 {
		t.Errorf("theme-change notification carried font size %d, want the reloaded 33", sizes[1])
	}

	// Resolving is never gated, though passing the config on can be. A mode
	// disabled now and enabled later must not draw with pre-reload colors.
	disabled := config.DefaultConfig()
	disabled.Hints.Enabled = false
	disabled.Hints.UI.FontSize = 44

	resolver.Apply(disabled)

	if got := resolver.Style().Hints.FontSize(); got != 44 {
		t.Errorf("resolved hints font size = %d, want 44 from the reload that disabled hints", got)
	}
}

// TestStyleResolver_ConcurrentApplyRead is meant to run under -race.
func TestStyleResolver_ConcurrentApplyRead(t *testing.T) {
	t.Parallel()

	reloaded := config.DefaultConfig()
	reloaded.Hints.UI.FontSize = 41

	resolver := overlay.NewStyleResolver(
		&headlessManager{},
		config.DefaultConfig(),
		&countingTheme{},
		zap.NewNop(),
	)

	var waiter sync.WaitGroup

	waiter.Add(3)

	go func() {
		defer waiter.Done()

		for range 200 {
			resolver.Apply(reloaded)
		}
	}()

	go func() {
		defer waiter.Done()

		for range 200 {
			resolver.Refresh()
		}
	}()

	go func() {
		defer waiter.Done()

		for range 200 {
			_ = resolver.Style()
		}
	}()

	waiter.Wait()

	// Every reload applied the same config. Whichever writer went last, Style
	// must hold it.
	if got := resolver.Style().Hints.FontSize(); got != 41 {
		t.Errorf("resolved hints font size = %d, want 41: a theme change reverted a reload", got)
	}
}

// markerFontResolver is a fake platform font resolver. It wraps the name in a
// marker to tell a resolved family from one copied from config.
type markerFontResolver struct{}

func (markerFontResolver) Resolve(family string) string {
	return "resolved(" + family + ")"
}

// writtenAlias is a generic alias no font engine reads literally, and
// resolvedAlias is what markerFontResolver returns for it. A family still equal
// to writtenAlias was not resolved.
const (
	writtenAlias  = "sans_serif"
	resolvedAlias = "resolved(" + writtenAlias + ")"
)

// TestStyleResolver_FontFamilies is for #1305. Not
// parallel because the font resolver is process-wide.
func TestStyleResolver_FontFamilies(t *testing.T) {
	ports.SetFontResolver(markerFontResolver{})
	t.Cleanup(func() { ports.SetFontResolver(nil) })

	cfg := config.DefaultConfig()
	cfg.MonitorSelect.UI.FontFamily = writtenAlias
	cfg.MonitorSelect.UI.SubtitleFontFamily = "mono space"
	cfg.VirtualPointer.UI.FontFamily = "sans-serif"

	style := overlay.NewStyleResolver(
		&headlessManager{}, cfg, &countingTheme{}, zap.NewNop(),
	).Style()

	cases := []struct {
		name string
		got  string
		want string
	}{
		{"monitor-select label", style.MonitorSelect.FontFamily, resolvedAlias},
		{"monitor-select subtitle", style.MonitorSelect.SubtitleFontFamily, "resolved(mono space)"},
		{"virtual pointer", style.VirtualPointer.FontFamily, "resolved(sans-serif)"},
	}

	for _, testCase := range cases {
		if testCase.got != testCase.want {
			t.Errorf(
				"%s font family = %q, want %q: the configured family never reached the resolver",
				testCase.name,
				testCase.got,
				testCase.want,
			)
		}
	}
}

// TestStyleResolver_PointerFamily is for
// #1305. Not parallel because the font resolver is process-wide.
func TestStyleResolver_PointerFamily(t *testing.T) {
	ports.SetFontResolver(markerFontResolver{})
	t.Cleanup(func() { ports.SetFontResolver(nil) })

	cfg := config.DefaultConfig()
	cfg.VirtualPointer.UI.FontFamily = writtenAlias

	manager := &styleTestManager{}
	resolver := overlay.NewStyleResolver(
		manager,
		config.DefaultConfig(),
		&countingTheme{},
		zap.NewNop(),
	)

	resolver.Apply(cfg)

	pointers, _ := manager.notifications()
	if len(pointers) != 1 {
		t.Fatalf("a config reload notified %d times, want 1", len(pointers))
	}

	if got := pointers[0].FontFamily; got != resolvedAlias {
		t.Errorf(
			"notified virtual pointer font family = %q, want the resolved %q",
			got,
			resolvedAlias,
		)
	}
}

// TestStyleResolver_PointerCharSize is for #1337. The macOS components read
// the pointer char and size from config.
func TestStyleResolver_PointerCharSize(t *testing.T) {
	t.Parallel()

	// Set empty on purpose. Omitted keys get config defaults, so only an explicit
	// empty string or zero is passed to the resolver.
	cfg := config.DefaultConfig()
	cfg.VirtualPointer.UI.Char = ""
	cfg.VirtualPointer.UI.FontSize = 0

	manager := &styleTestManager{}
	resolver := overlay.NewStyleResolver(
		manager,
		config.DefaultConfig(),
		&countingTheme{},
		zap.NewNop(),
	)

	resolver.Apply(cfg)

	pointers, _ := manager.notifications()
	if len(pointers) != 1 {
		t.Fatalf("a config reload notified %d times, want 1", len(pointers))
	}

	if got := pointers[0].Char; got != config.DefaultVirtualPointerChar {
		t.Errorf(
			"notified virtual pointer char = %q, want the settled default %q",
			got,
			config.DefaultVirtualPointerChar,
		)
	}

	if got := pointers[0].FontSize; got != config.DefaultVirtualPointerFontSize {
		t.Errorf(
			"notified virtual pointer font size = %d, want the settled default %d",
			got,
			config.DefaultVirtualPointerFontSize,
		)
	}
}

// TestAdapterShowFrame_PointerFamily is for #1305. Not
// parallel because the font resolver is process-wide.
func TestAdapterShowFrame_PointerFamily(t *testing.T) {
	ports.SetFontResolver(markerFontResolver{})
	t.Cleanup(func() { ports.SetFontResolver(nil) })

	cfg := config.DefaultConfig()
	cfg.VirtualPointer.UI.FontFamily = writtenAlias

	manager := newScreenManager()
	resolver := overlay.NewStyleResolver(manager, cfg, &countingTheme{}, zap.NewNop())
	adapter := overlay.NewAdapter(manager, resolver, zap.NewNop())

	err := adapter.ShowFrame(context.Background(), ports.RecursiveGridFrame{
		Bounds: image.Rect(10, 20, 210, 220),
		Layout: ports.RecursiveGridLayout{
			Keys:       "uiop",
			Dimensions: domain.GridDimensions{Rows: 2, Cols: 2},
		},
		NextLayout: ports.RecursiveGridLayout{
			Keys:       "hjkl",
			Dimensions: domain.GridDimensions{Rows: 2, Cols: 2},
		},
		Pointer: ports.GridPointer{Visible: true, Position: image.Pt(30, 40)},
	})
	if err != nil {
		t.Fatalf("ShowFrame() error = %v", err)
	}

	if got := manager.recursiveGrid.pointer.FontName; got != resolvedAlias {
		t.Errorf(
			"pointer font name on the frame = %q, want the resolved %q",
			got,
			resolvedAlias,
		)
	}
}

// TestStyleResolver_SubtitleFallback is not parallel
// because the font resolver is process-wide.
func TestStyleResolver_SubtitleFallback(t *testing.T) {
	ports.SetFontResolver(markerFontResolver{})
	t.Cleanup(func() { ports.SetFontResolver(nil) })

	cfg := config.DefaultConfig()
	cfg.MonitorSelect.UI.FontFamily = "JetBrains Mono"
	cfg.MonitorSelect.UI.SubtitleFontFamily = ""

	style := overlay.NewStyleResolver(
		&headlessManager{}, cfg, &countingTheme{}, zap.NewNop(),
	).Style()

	if got := style.MonitorSelect.SubtitleFontFamily; got != style.MonitorSelect.FontFamily {
		t.Errorf(
			"subtitle font family = %q, want the label's %q",
			got,
			style.MonitorSelect.FontFamily,
		)
	}
}

func TestResolvedStyle_MissingSource(t *testing.T) {
	t.Parallel()

	if got := overlay.ResolvedStyle(nil); got != (overlay.Style{}) {
		t.Errorf("ResolvedStyle(nil) = %+v, want the zero Style", got)
	}

	var typedNil *overlay.StyleResolver

	if got := overlay.ResolvedStyle(typedNil); got != (overlay.Style{}) {
		t.Errorf("ResolvedStyle(typed nil) = %+v, want the zero Style", got)
	}
}
