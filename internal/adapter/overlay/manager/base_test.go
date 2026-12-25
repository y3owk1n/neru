package manager_test

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

func TestBase_SwitchToRealTransitions(t *testing.T) {
	t.Parallel()

	base := manager.NewBase(nil)

	var got []manager.StateChange

	base.Subscribe(func(change manager.StateChange) {
		got = append(got, change)
	})

	base.SwitchTo(manager.ModeHints)
	base.SwitchTo(manager.ModeHints) // no-op: already active
	base.SwitchTo(manager.ModeIdle)

	if len(got) != 2 {
		t.Fatalf("subscriber saw %d transitions, want 2", len(got))
	}

	if got[0].Prev() != manager.ModeIdle || got[0].Next() != manager.ModeHints {
		t.Errorf("first transition = %s->%s, want idle->hints", got[0].Prev(), got[0].Next())
	}

	if got[1].Prev() != manager.ModeHints || got[1].Next() != manager.ModeIdle {
		t.Errorf("second transition = %s->%s, want hints->idle", got[1].Prev(), got[1].Next())
	}

	if base.Mode() != manager.ModeIdle {
		t.Errorf("Mode() = %s, want idle", base.Mode())
	}
}

func TestBase_Unsubscribe(t *testing.T) {
	t.Parallel()

	base := manager.NewBase(nil)

	calls := 0
	id := base.Subscribe(func(manager.StateChange) { calls++ })

	base.SwitchTo(manager.ModeGrid)
	base.Unsubscribe(id)
	base.SwitchTo(manager.ModeIdle)

	if calls != 1 {
		t.Errorf("subscriber called %d times, want 1 (unsubscribed before second switch)", calls)
	}
}

func TestBase_IndicatorNoRender(t *testing.T) {
	t.Parallel()

	base := manager.NewBase(nil)

	for _, indicator := range []ports.Indicator{
		ports.ModeIndicator,
		ports.StickyModifiersIndicator,
		ports.VirtualPointerIndicator,
	} {
		base.ShowIndicator(indicator)
		base.HideIndicator(indicator)
		base.ResizeIndicatorToActiveScreen(indicator)
	}

	if got := base.ModeIndicatorOverlay(); got != nil {
		t.Errorf("ModeIndicatorOverlay() = %v, want nil with nothing registered", got)
	}
}

func TestBase_GridPointerNoRender(t *testing.T) {
	t.Parallel()

	base := manager.NewBase(nil)

	for _, mode := range []manager.Mode{
		manager.ModeGrid,
		manager.ModeRecursiveGrid,
		manager.ModeBisect,
		manager.ModeHints,
		manager.ModeScroll,
		manager.ModeMonitorSelect,
		manager.ModeIdle,
	} {
		base.DrawGridPointer(mode, image.Pt(10, 20), manager.PointerAppearance{
			FontSize:  12,
			FillColor: "#ffffff",
		})
		base.HideGridPointer(mode)
	}

	if got := base.GridOverlay(); got != nil {
		t.Errorf("GridOverlay() = %v, want nil with nothing registered", got)
	}
}
