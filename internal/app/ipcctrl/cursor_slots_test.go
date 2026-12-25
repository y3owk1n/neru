package ipcctrl

import (
	"context"
	"image"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/app/services"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
	portmocks "github.com/y3owk1n/neru/v2/internal/ports/mocks"
)

// cursorSlotHarness drives the two cursor actions against a fake pointer, so a
// test sets the cursor and sees where a restore put it.
type cursorSlotHarness struct {
	handler *Controller
	// position is what the next save captures.
	position image.Point
	// moves records every point a restore moved to.
	moves []image.Point
}

func newCursorSlotHarness(t *testing.T) *cursorSlotHarness {
	t.Helper()

	harness := &cursorSlotHarness{}

	system := &portmocks.MockSystemPort{
		CursorPositionFunc: func(context.Context) (image.Point, error) {
			return harness.position, nil
		},
		MoveCursorToPointFunc: func(_ context.Context, point image.Point, _ bool) error {
			harness.moves = append(harness.moves, point)

			return nil
		},
	}

	harness.handler = &Controller{
		ActionService: services.NewActionService(
			&portmocks.MockAccessibilityPort{},
			&portmocks.MockMousePort{},
			&portmocks.MockOverlayPort{},
			system,
			zap.NewNop(),
		),
		AppState:    state.NewAppState(),
		cursorSlots: state.NewCursorSlots(),
		Logger:      zap.NewNop(),
	}

	return harness
}

// save captures at into the slot args name.
func (h *cursorSlotHarness) save(t *testing.T, at image.Point, args ...string) ipc.Response {
	t.Helper()

	h.position = at

	return h.handler.handleAction(context.Background(), ipc.Command{
		Args: append([]string{"save_cursor_pos"}, args...),
	})
}

func (h *cursorSlotHarness) restore(t *testing.T, args ...string) ipc.Response {
	t.Helper()

	return h.handler.handleAction(context.Background(), ipc.Command{
		Args: append([]string{"restore_cursor_pos"}, args...),
	})
}

func TestCursorSlots_NamedVsDefault(t *testing.T) {
	t.Parallel()

	harness := newCursorSlotHarness(t)

	outer := image.Point{X: 10, Y: 20}
	inner := image.Point{X: 900, Y: 800}

	harness.save(t, outer)
	harness.save(t, inner, "--slot=inner")

	harness.restore(t, "--slot=inner")
	harness.restore(t)

	want := []image.Point{inner, outer}
	if len(harness.moves) != len(want) {
		t.Fatalf("cursor moves = %v, want %v", harness.moves, want)
	}

	for idx, point := range want {
		if harness.moves[idx] != point {
			t.Fatalf("cursor moves = %v, want %v", harness.moves, want)
		}
	}
}

func TestCursorSlots_RestoreConsumes(t *testing.T) {
	t.Parallel()

	harness := newCursorSlotHarness(t)

	harness.save(t, image.Point{X: 5, Y: 5})
	harness.restore(t)

	resp := harness.restore(t)
	if !resp.Success || resp.Code != ipc.CodeOK {
		t.Fatalf("second restore_cursor_pos = %+v, want success", resp)
	}

	if len(harness.moves) != 1 {
		t.Fatalf("cursor moves = %v, want the second restore to move nothing", harness.moves)
	}
}

func TestCursorSlots_DefaultName(t *testing.T) {
	t.Parallel()

	harness := newCursorSlotHarness(t)

	saved := image.Point{X: 42, Y: 43}

	harness.save(t, saved, "--slot="+state.DefaultCursorSlot)

	if resp := harness.restore(t); !resp.Success {
		t.Fatalf("restore_cursor_pos = %+v, want success", resp)
	}

	if len(harness.moves) != 1 || harness.moves[0] != saved {
		t.Fatalf("cursor moves = %v, want [%v]", harness.moves, saved)
	}
}

func TestCursorSlots_InvalidNames(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		slot string
	}{
		{name: "empty", slot: "--slot="},
		{name: "leading digit", slot: "--slot=9lives"},
		{name: "looks like a flag", slot: "--slot=--center"},
		{name: "dot", slot: "--slot=a.b"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			harness := newCursorSlotHarness(t)

			resp := harness.save(t, image.Point{X: 1, Y: 1}, testCase.slot)
			if resp.Success || resp.Code != ipc.CodeInvalidInput {
				t.Fatalf("save_cursor_pos %s = %+v, want invalid input", testCase.slot, resp)
			}
		})
	}
}
