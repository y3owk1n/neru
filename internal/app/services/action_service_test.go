package services_test

import (
	"context"
	"image"
	"strings"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/app/services"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/action"
	"github.com/y3owk1n/neru/internal/ports"
	portmocks "github.com/y3owk1n/neru/internal/ports/mocks"
)

const leftClickAction = "left_click"

func newTestActionService(
	mouse *portmocks.MockMousePort,
	sys ports.SystemPort,
) *services.ActionService {
	return services.NewActionService(
		&portmocks.MockAccessibilityPort{},
		mouse,
		&portmocks.MockOverlayPort{},
		sys,
		zap.NewNop(),
	)
}

func TestPerformActionAtPoint_Indicator(t *testing.T) {
	tests := []struct {
		name     string
		enabled  bool
		actions  []string
		act      string
		wantDraw bool
	}{
		{
			name:     "enabled and listed",
			enabled:  true,
			actions:  []string{leftClickAction},
			act:      leftClickAction,
			wantDraw: true,
		},
		{
			name:    "disabled",
			enabled: false,
			actions: []string{leftClickAction},
			act:     leftClickAction,
		},
		{
			name:    "unlisted action",
			enabled: true,
			actions: []string{leftClickAction},
			act:     "right_click",
		},
		{
			name:     "deprecated config name",
			enabled:  true,
			actions:  []string{"mouse_down"},
			act:      "left_mouse_down",
			wantDraw: true,
		},
		// A typo in the config list matches nothing and does not panic.
		{
			name:    "unparseable entry",
			enabled: true,
			actions: []string{"not_an_action"},
			act:     "right_mouse_toggle",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mouse := &portmocks.MockMousePort{
				PerformActionAtPointFunc: func(
					context.Context,
					action.Type,
					image.Point,
					action.Modifiers,
				) error {
					return nil
				},
			}

			var (
				drawn    bool
				gotPoint image.Point
				gotStyle ports.MouseActionIndicatorStyle
			)

			overlay := &portmocks.MockOverlayPort{
				DrawMouseActionIndicatorFunc: func(
					point image.Point,
					style ports.MouseActionIndicatorStyle,
				) {
					drawn = true
					gotPoint = point
					gotStyle = style
				},
			}

			service := services.NewActionService(
				&portmocks.MockAccessibilityPort{},
				mouse,
				overlay,
				&portmocks.MockSystemPort{},
				zap.NewNop(),
			)
			cfg := config.DefaultConfig().MouseAction
			cfg.Enabled = test.enabled
			cfg.Actions = test.actions
			service.UpdateConfig(cfg)

			point := image.Point{X: 10, Y: 20}

			err := service.PerformActionAtPoint(context.Background(), test.act, point, 0)
			if err != nil {
				t.Fatalf("PerformActionAtPoint() error = %v", err)
			}

			if drawn != test.wantDraw {
				t.Fatalf("indicator drawn = %v, want %v", drawn, test.wantDraw)
			}

			if !test.wantDraw {
				return
			}

			if gotPoint != point {
				t.Fatalf("unexpected indicator point: %v", gotPoint)
			}

			if gotStyle.Size != cfg.UI.Size || gotStyle.DurationMS != cfg.Animation.DurationMS {
				t.Fatalf("unexpected indicator style: %+v", gotStyle)
			}
		})
	}
}

func TestMoveMouseTo_Clamps(t *testing.T) {
	ctx := context.Background()

	var moved image.Point

	waitCalled := false

	sys := &portmocks.MockSystemPort{
		ScreenBoundsFunc: func(context.Context) (image.Rectangle, error) {
			return image.Rect(0, 0, 100, 100), nil
		},
		MoveCursorToPointFunc: func(_ context.Context, p image.Point, _ bool) error {
			moved = p

			return nil
		},
		WaitForCursorIdleFunc: func(context.Context) error {
			waitCalled = true

			return nil
		},
	}
	service := newTestActionService(&portmocks.MockMousePort{}, sys)

	err := service.MoveMouseTo(ctx, 1000, -5)
	if err != nil {
		t.Fatalf("MoveMouseTo() error = %v", err)
	}

	if moved != (image.Point{X: 99, Y: 0}) {
		t.Fatalf("MoveMouseTo() moved to %v, want (99,0)", moved)
	}

	if !waitCalled {
		t.Fatal("MoveMouseTo() expected WaitForCursorIdle to be called")
	}
}

type relativeCursorSystem struct {
	*portmocks.MockSystemPort

	handled bool
	moved   image.Point
}

func (s *relativeCursorSystem) MoveCursorBy(
	_ context.Context,
	delta image.Point,
) (bool, error) {
	s.moved = delta

	return s.handled, nil
}

func TestMoveMouseRelative_Native(t *testing.T) {
	tests := []struct {
		name     string
		scale    float64
		scaleErr error
		want     image.Point
	}{
		{name: "unscaled", scale: 1, want: image.Point{X: 10, Y: -5}},
		{name: "200%", scale: 2, want: image.Point{X: 20, Y: -10}},
		{
			name:     "scale not supported",
			scaleErr: derrors.New(derrors.CodeNotSupported, "no scale"),
			want:     image.Point{X: 10, Y: -5},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			sys := &relativeCursorSystem{
				MockSystemPort: &portmocks.MockSystemPort{
					CursorPositionFunc: func(context.Context) (image.Point, error) {
						t.Fatal(
							"CursorPosition() should not be called for native relative movement",
						)

						return image.Point{}, nil
					},
					ScreenScaleFunc: func(context.Context, image.Rectangle) (float64, error) {
						return test.scale, test.scaleErr
					},
				},
				handled: true,
			}
			service := newTestActionService(&portmocks.MockMousePort{}, sys)

			err := service.MoveMouseRelative(context.Background(), 10, -5)
			if err != nil {
				t.Fatalf("MoveMouseRelative() error = %v", err)
			}

			if sys.moved != test.want {
				t.Fatalf("MoveMouseRelative() delta = %v, want %v", sys.moved, test.want)
			}
		})
	}
}

func TestMoveCursorToPointAndWait(t *testing.T) {
	ctx := context.Background()

	moved := false
	waitCalled := false

	sys := &portmocks.MockSystemPort{
		MoveCursorToPointFunc: func(_ context.Context, p image.Point, _ bool) error {
			moved = true

			if p != (image.Point{X: 12, Y: 34}) {
				t.Fatalf("MoveCursorToPointAndWait() point = %v, want (12,34)", p)
			}

			if waitCalled {
				t.Fatal("WaitForCursorIdle called before MoveCursorToPoint completed")
			}

			return nil
		},
		WaitForCursorIdleFunc: func(context.Context) error {
			waitCalled = true

			if !moved {
				t.Fatal("WaitForCursorIdle called before MoveCursorToPoint")
			}

			return nil
		},
	}

	service := newTestActionService(&portmocks.MockMousePort{}, sys)

	err := service.MoveCursorToPointAndWait(ctx, image.Point{X: 12, Y: 34})
	if err != nil {
		t.Fatalf("MoveCursorToPointAndWait() error = %v", err)
	}

	if !waitCalled {
		t.Fatal("MoveCursorToPointAndWait() expected WaitForCursorIdle to be called")
	}
}

// Reported as an accessibility failure, it would point the user at a
// permission they already granted.
func TestMoveMouseToCenterOfWindow_NotSupported(t *testing.T) {
	refusal := derrors.New(
		derrors.CodeNotSupported,
		"no focused-window geometry source on linux backend wayland-wlroots",
	)

	sys := &portmocks.MockSystemPort{
		FocusedWindowBoundsFunc: func(context.Context) (image.Rectangle, bool, error) {
			return image.Rectangle{}, false, refusal
		},
	}
	service := newTestActionService(&portmocks.MockMousePort{}, sys)

	err := service.MoveMouseToCenterOfWindow(context.Background(), 0, 0)
	if !derrors.IsNotSupported(err) {
		t.Fatalf("MoveMouseToCenterOfWindow() error = %v (code %q), want CodeNotSupported",
			err, derrors.GetCode(err))
	}

	if !strings.Contains(derrors.Message(err), "wayland-wlroots") {
		t.Errorf("error message %q drops what the platform said was missing",
			derrors.Message(err))
	}
}

func TestMoveMouseToCenterOfWindow_RealFailure(t *testing.T) {
	sys := &portmocks.MockSystemPort{
		FocusedWindowBoundsFunc: func(context.Context) (image.Rectangle, bool, error) {
			return image.Rectangle{}, false, derrors.New(
				derrors.CodeBridgeFailed,
				"X connection lost",
			)
		},
	}
	service := newTestActionService(&portmocks.MockMousePort{}, sys)

	err := service.MoveMouseToCenterOfWindow(context.Background(), 0, 0)
	if derrors.GetCode(err) != derrors.CodeAccessibilityFailed {
		t.Fatalf("MoveMouseToCenterOfWindow() code = %q, want %q",
			derrors.GetCode(err), derrors.CodeAccessibilityFailed)
	}
}

// syncingSystemPort is a MockSystemPort that also implements
// ports.CursorSynchronizer, like the Wayland adapter whose cursor cache goes
// stale when the mouse moves.
type syncingSystemPort struct {
	portmocks.MockSystemPort

	synced  bool
	syncErr error
	// position is what CursorPosition reports. SyncCursorPosition sets it to
	// physical, as the adapter rereads the real pointer.
	position image.Point
	physical image.Point
}

func (s *syncingSystemPort) SyncCursorPosition(ctx context.Context) error {
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		return derrors.New(derrors.CodeInternal, "sync ran without a deadline")
	}

	s.synced = true

	if s.syncErr != nil {
		return s.syncErr
	}

	s.position = s.physical

	return nil
}

// On Wayland with no mode active, a hand-moved mouse leaves the cache stale.
func TestActionService_StaleCursorCache(t *testing.T) {
	tests := []struct {
		name    string
		syncErr error
		want    image.Point
	}{
		{name: "sync succeeds, physical position wins", want: image.Point{X: 300, Y: 400}},
		{
			name:    "sync fails, cached position still returned",
			syncErr: derrors.New(derrors.CodeTimeout, "hyprctl"),
			want:    image.Point{X: 10, Y: 20},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			sys := &syncingSystemPort{
				syncErr:  testCase.syncErr,
				position: image.Point{X: 10, Y: 20},
				physical: image.Point{X: 300, Y: 400},
			}
			sys.CursorPositionFunc = func(context.Context) (image.Point, error) {
				return sys.position, nil
			}

			svc := newTestActionService(&portmocks.MockMousePort{}, sys)

			got, err := svc.CursorPositionForAction(context.Background())
			if err != nil {
				t.Fatalf("CursorPositionForAction() error = %v", err)
			}

			if !sys.synced {
				t.Fatal("CursorPositionForAction() did not sync the cursor cache")
			}

			if got != testCase.want {
				t.Errorf("CursorPositionForAction() = %v, want %v", got, testCase.want)
			}
		})
	}
}

func TestActionService_ReleaseHeldButtons(t *testing.T) {
	system := &settlingSystemPort{}

	settledAtReleaseTime := -1
	mockMouse := &portmocks.MockMousePort{
		ReleaseHeldButtonsFunc: func(context.Context) error {
			settledAtReleaseTime = system.settleCalls

			return nil
		},
	}

	svc := newTestActionService(mockMouse, system)

	err := svc.ReleaseHeldButtons(context.Background())
	if err != nil {
		t.Fatalf("ReleaseHeldButtons() error = %v", err)
	}

	if settledAtReleaseTime != 1 {
		t.Fatalf("settle calls at release time = %d, want 1", settledAtReleaseTime)
	}
}

func TestPerformActionAtPoint_InvalidAction(t *testing.T) {
	service := newTestActionService(&portmocks.MockMousePort{}, &portmocks.MockSystemPort{})

	err := service.PerformActionAtPoint(context.Background(), "not_real", image.Point{}, 0)
	if err == nil {
		t.Fatal("expected error for invalid action string")
	}
}

func TestPerformActionAtPoint_SettlesCursor(t *testing.T) {
	tests := []struct {
		act        string
		wantSettle int
	}{
		{leftClickAction, 1},
		{"left_mouse_down", 1},
		{"move_mouse", 0},
	}

	for _, test := range tests {
		t.Run(test.act, func(t *testing.T) {
			system := &settlingSystemPort{}
			settledAtAction := -1
			mouse := &portmocks.MockMousePort{
				PerformActionAtPointFunc: func(
					context.Context, action.Type, image.Point, action.Modifiers,
				) error {
					settledAtAction = system.settleCalls

					return nil
				},
			}

			err := newTestActionService(mouse, system).
				PerformActionAtPoint(context.Background(), test.act, image.Point{X: 5, Y: 5}, 0)
			if err != nil {
				t.Fatalf("PerformActionAtPoint() error = %v", err)
			}

			if settledAtAction != test.wantSettle {
				t.Errorf(
					"settle calls before the action = %d, want %d",
					settledAtAction,
					test.wantSettle,
				)
			}
		})
	}
}
