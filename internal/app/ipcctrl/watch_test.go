package ipcctrl_test

import (
	"context"
	"encoding/json"
	"image"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/app/ipcctrl"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/config/loader"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/event"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
	portmocks "github.com/y3owk1n/neru/v2/internal/ports/mocks"
)

// eventSnapshot is the event name of a snapshot line.
const eventSnapshot = "snapshot"

// watchController is a controller whose watch streams bus.
func watchController(bus *event.Bus) *ipcctrl.Controller {
	cfg := config.DefaultConfig()

	return ipcctrl.New(ipcctrl.Deps{
		ConfigService: loader.NewService(cfg, "", zap.NewNop(), nil),
		AppState:      state.NewAppState(),
		Config:        cfg,
		System:        &portmocks.MockSystemPort{},
		Events:        bus,
	})
}

// watchLines runs a watch with args until ctx ends and sends each line to the
// returned channel as a decoded JSON object. With a non-nil gate, the watch
// sends on gate when the first line is ready and then waits to receive.
func watchLines(
	ctx context.Context,
	t *testing.T,
	controller *ipcctrl.Controller,
	gate chan struct{},
	args ...string,
) (<-chan map[string]any, <-chan error) {
	t.Helper()

	lines := make(chan map[string]any, 256)
	done := make(chan error, 1)

	go func() {
		first := true

		watch := ipc.Command{Action: domain.CommandWatch, Args: args}
		done <- controller.HandleWatch(ctx, watch, func(value any) error {
			if first && gate != nil {
				gate <- struct{}{}

				<-gate
			}

			first = false

			encoded, marshalErr := json.Marshal(value)
			if marshalErr != nil {
				return marshalErr
			}

			var line map[string]any

			unmarshalErr := json.Unmarshal(encoded, &line)
			if unmarshalErr != nil {
				return unmarshalErr
			}

			lines <- line

			return nil
		})
	}()

	return lines, done
}

// nextLine waits for one line.
func nextLine(t *testing.T, lines <-chan map[string]any) map[string]any {
	t.Helper()

	select {
	case line := <-lines:
		return line
	case <-time.After(5 * time.Second):
		t.Fatal("no line within 5s")

		return nil
	}
}

func TestController_WatchStatusFirst(t *testing.T) {
	bus := event.NewBus(nil)
	ctx, cancel := context.WithCancel(t.Context())
	lines, done := watchLines(ctx, t, watchController(bus), nil)

	snapshot := nextLine(t, lines)
	if snapshot["event"] != eventSnapshot || snapshot["seq"] != float64(0) {
		t.Fatalf("first line = %v, want the snapshot at seq 0", snapshot)
	}

	status, isMap := snapshot["status"].(map[string]any)
	if !isMap || status["mode"] != "idle" || status["enabled"] != true {
		t.Fatalf(
			"snapshot status = %v, want the status neru status --json prints",
			snapshot["status"],
		)
	}

	bus.Publish(event.Event{Name: event.ModeEnter, Mode: actionHints})
	bus.Publish(event.Event{Name: event.ConfigReload, OK: false})

	entered := nextLine(t, lines)
	if entered["seq"] != float64(1) || entered["event"] != "mode_enter" ||
		entered["mode"] != "hints" {
		t.Errorf("second line = %v, want mode_enter hints at seq 1", entered)
	}

	reloaded := nextLine(t, lines)
	if reloaded["event"] != "config_reload" {
		t.Fatalf("third line = %v, want config_reload", reloaded)
	}

	if ok, sent := reloaded["ok"]; !sent || ok != false {
		t.Errorf("config_reload line = %v, want ok: false on the wire", reloaded)
	}

	cancel()

	err := <-done
	if err != nil {
		t.Errorf("HandleWatch() = %v after its client left, want nil", err)
	}
}

func TestController_WatchResync(t *testing.T) {
	bus := event.NewBus(nil)
	gate := make(chan struct{})
	lines, _ := watchLines(t.Context(), t, watchController(bus), gate)

	// Held at its first line, the watch has subscribed, so these queue behind
	// the snapshot and overflow its buffer.
	<-gate

	const published = 80

	for range published {
		bus.Publish(event.Event{Name: event.Enable})
	}

	gate <- struct{}{}

	nextLine(t, lines)

	// Nothing is published after the overflow, so the watch must notice the loss
	// once it drains its queue.
	delivered := 0

	for {
		line := nextLine(t, lines)
		if line["event"] != eventSnapshot {
			delivered++

			continue
		}

		dropped, _ := line["dropped"].(float64)
		if line["seq"] != float64(published) || delivered+int(dropped) != published {
			t.Errorf("delivered %d, then snapshot %v, want one at seq %d accounting for the rest",
				delivered, line, published)
		}

		return
	}
}

func TestController_WatchFilter(t *testing.T) {
	bus := event.NewBus(nil)
	lines, _ := watchLines(t.Context(), t, watchController(bus), nil, "--event=mode_enter")

	if snapshot := nextLine(t, lines); snapshot["event"] != eventSnapshot {
		t.Fatalf("first line = %v, want the snapshot", snapshot)
	}

	bus.Publish(event.Event{Name: event.ModeEnter, Mode: actionHints})
	bus.Publish(event.Event{Name: event.AppFocus, BundleID: "com.example"})
	bus.Publish(event.Event{Name: event.ModeExit, Mode: actionHints})
	bus.Publish(event.Event{Name: event.ModeEnter, Mode: "grid"})

	for _, wantSeq := range []float64{1, 4} {
		line := nextLine(t, lines)
		if line["event"] != "mode_enter" || line["seq"] != wantSeq {
			t.Errorf("line = %v, want mode_enter at seq %v", line, wantSeq)
		}
	}
}

func TestController_WatchFilteredDrops(t *testing.T) {
	bus := event.NewBus(nil)
	gate := make(chan struct{})
	lines, _ := watchLines(t.Context(), t, watchController(bus), gate, "--event=enable")

	<-gate

	const named = 80

	for range named {
		bus.Publish(event.Event{Name: event.Enable})
		bus.Publish(event.Event{Name: event.Disable})
	}

	gate <- struct{}{}

	nextLine(t, lines)

	delivered := 0

	for {
		line := nextLine(t, lines)
		if line["event"] == "enable" {
			delivered++

			continue
		}

		dropped, _ := line["dropped"].(float64)
		if line["event"] != eventSnapshot || line["seq"] != float64(2*named) ||
			delivered+int(dropped) != named {
			t.Errorf("delivered %d enable lines, then %v, want a snapshot at seq %d "+
				"accounting for the other enable events only", delivered, line, 2*named)
		}

		return
	}
}

func TestController_WatchFilteredBuffer(t *testing.T) {
	bus := event.NewBus(nil)
	gate := make(chan struct{})
	lines, _ := watchLines(t.Context(), t, watchController(bus), gate, "--event=enable")

	<-gate

	for range 200 {
		bus.Publish(event.Event{Name: event.Disable})
	}

	bus.Publish(event.Event{Name: event.Enable})

	gate <- struct{}{}

	nextLine(t, lines)

	if line := nextLine(t, lines); line["event"] != "enable" || line["seq"] != float64(201) {
		t.Errorf("line = %v, want the enable event at seq 201 with no snapshot before it", line)
	}
}

func TestController_WatchBadFilter(t *testing.T) {
	for _, args := range [][]string{
		{"--event=focus_stolen"},
		{"--event=snapshot"},
		{"--event"},
		{"--event="},
		{"--event=mode_enter,"},
		{"--loud"},
	} {
		t.Run(args[0], func(t *testing.T) {
			err := watchController(event.NewBus(nil)).HandleWatch(
				t.Context(),
				ipc.Command{Action: domain.CommandWatch, Args: args},
				func(value any) error {
					t.Errorf("sent %v for a refused watch", value)

					return nil
				},
			)
			if !derrors.IsCode(err, derrors.CodeInvalidInput) {
				t.Errorf("HandleWatch(%v) = %v, want CodeInvalidInput", args, err)
			}
		})
	}
}

func TestController_WatchNoBus(t *testing.T) {
	err := watchController(nil).HandleWatch(
		t.Context(),
		ipc.Command{Action: domain.CommandWatch},
		func(any) error {
			t.Error("a watch with no bus emitted a line")

			return nil
		},
	)
	if !derrors.IsNotSupported(err) {
		t.Errorf("HandleWatch() = %v, want not supported", err)
	}
}

// Watch keys several events carry.
const (
	keyMode   = "mode"
	keyAction = "action"
)

func TestController_WatchEventFields(t *testing.T) {
	tests := []struct {
		name string
		evt  event.Event
		want map[string]any
	}{
		{
			name: "completed exit names its action",
			evt: event.Event{
				Name: event.ModeExit, Mode: actionHints,
				Reason: event.ExitCompleted, Action: "move_mouse",
			},
			want: map[string]any{
				keyMode:   actionHints,
				"reason":  "completed",
				keyAction: "move_mouse",
			},
		},
		{
			name: "selection names the action it ran and where",
			evt: event.Event{
				Name: event.Select, Mode: actionHints, Action: string(action.NameLeftClick),
				Point: image.Pt(812, 440),
			},
			want: map[string]any{
				keyMode:   actionHints,
				keyAction: string(action.NameLeftClick),
				"x":       float64(812),
				"y":       float64(440),
			},
		},
		{
			name: "selection with no action at the origin",
			evt:  event.Event{Name: event.Select, Mode: actionGrid},
			want: map[string]any{keyMode: actionGrid, "x": float64(0), "y": float64(0)},
		},
		{
			name: "toggle switched off",
			evt:  event.Event{Name: event.ScrollInvert, On: false},
			want: map[string]any{"on": false},
		},
		{
			name: "cursor saved at the origin",
			evt:  event.Event{Name: event.CursorSave, Slot: "default"},
			want: map[string]any{"slot": "default", "x": float64(0), "y": float64(0)},
		},
		{
			name: "cursor restored",
			evt:  event.Event{Name: event.CursorRestore, Slot: "back"},
			want: map[string]any{"slot": "back"},
		},
		{
			name: "sticky modifiers released",
			evt:  event.Event{Name: event.StickyModifiers},
			want: map[string]any{"modifiers": ""},
		},
		{
			name: "monitor moved",
			evt:  event.Event{Name: event.MonitorMove, Monitor: "DELL U2720Q"},
			want: map[string]any{"monitor": "DELL U2720Q"},
		},
		{
			name: "screen changed",
			evt:  event.Event{Name: event.ScreenChange},
			want: map[string]any{},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			bus := event.NewBus(nil)
			lines, _ := watchLines(t.Context(), t, watchController(bus), nil)
			nextLine(t, lines)

			bus.Publish(testCase.evt)

			line := nextLine(t, lines)
			delete(line, "seq")

			if line["event"] != string(testCase.evt.Name) {
				t.Fatalf("line = %v, want event %s", line, testCase.evt.Name)
			}

			delete(line, "event")

			if len(line) != len(testCase.want) {
				t.Fatalf("line fields = %v, want exactly %v", line, testCase.want)
			}

			for key, value := range testCase.want {
				if line[key] != value {
					t.Errorf("line[%q] = %v, want %v", key, line[key], value)
				}
			}
		})
	}
}
