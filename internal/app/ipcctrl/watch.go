package ipcctrl

import (
	"context"
	"slices"
	"strings"

	"github.com/y3owk1n/neru/internal/adapter/ipc"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/event"
)

const (
	// watchBuffer is how many events a watcher queues for a slow client.
	watchBuffer = 64

	// watchSnapshot is the event name of a watch's first line. Events after it
	// have higher seq numbers.
	watchSnapshot = "snapshot"

	// watchEventFlag filters which events a watch sends.
	watchEventFlag = "--event"

	// msgWatchEventValue is the error for --event without a usable value.
	msgWatchEventValue = "--event requires a value (use comma-separated: --event=mode_enter,mode_exit)"
)

// HandleWatch serves `neru watch`: the status, then every event, until the
// client leaves or the daemon stops. It works while stopped so clients see the
// enable event.
//
// A watcher that falls behind gets a fresh snapshot in place of the missed
// events. With --event it sends only those events, plus every snapshot.
func (c *Controller) HandleWatch(
	ctx context.Context,
	cmd ipc.Command,
	emit func(value any) error,
) error {
	if c.Events == nil {
		return derrors.New(derrors.CodeNotSupported, "this daemon publishes no events")
	}

	wanted, err := watchFilter(cmd.Args)
	if err != nil {
		return err
	}

	// Subscribe before reading the status so no event falls between. One
	// published in between shows in both. Filtered out events don't fill the
	// buffer or count as missed.
	sub := c.Events.SubscribeTo(watchBuffer, wanted)
	defer sub.Stop()

	line, err := c.snapshotLine()
	if err != nil {
		return err
	}

	err = emit(line)
	if err != nil {
		return err
	}

	// last is the seq of the newest event the client has seen.
	last := line.Seq

	for {
		select {
		case <-ctx.Done():
			return nil
		case evt, open := <-sub.Events():
			if !open {
				return nil
			}

			switch {
			case evt.Seq <= last:
			case evt.Dropped > 0:
				// Events were lost before this one. A snapshot replaces
				// them and this one.
				last, err = c.resync(emit, sub, evt.Dropped+1)
			default:
				err = emit(watchLineFor(evt))
				last = evt.Seq
			}

			if err != nil {
				return err
			}

			// Caught up, so ask the bus for any loss no event reported. It only
			// drops while the buffer is full.
			if len(sub.Events()) > 0 {
				continue
			}

			if sub.Missed() > 0 {
				last, err = c.resync(emit, sub, 0)
				if err != nil {
					return err
				}
			}
		}
	}
}

// watchFilter turns the --event flags into the events to send, nil for all.
// Unknown arguments are refused before the first line.
func watchFilter(args []string) ([]event.Name, error) {
	var wanted []event.Name

	for idx := 0; idx < len(args); idx++ {
		value, found := strings.CutPrefix(args[idx], watchEventFlag+"=")
		if !found {
			if args[idx] != watchEventFlag {
				return nil, derrors.New(
					derrors.CodeInvalidInput,
					"unexpected argument for watch: "+args[idx],
				)
			}

			if idx+1 == len(args) {
				return nil, derrors.New(derrors.CodeInvalidInput, msgWatchEventValue)
			}

			idx++
			value = args[idx]
		}

		for name := range strings.SplitSeq(value, ",") {
			err := checkWatchEvent(name)
			if err != nil {
				return nil, err
			}

			wanted = append(wanted, event.Name(name))
		}
	}

	return wanted, nil
}

// checkWatchEvent refuses a name that isn't a watch event.
func checkWatchEvent(name string) error {
	switch {
	case name == "":
		return derrors.New(derrors.CodeInvalidInput, msgWatchEventValue)
	case name == watchSnapshot:
		return derrors.New(
			derrors.CodeInvalidInput,
			"snapshot lines always come, so --event takes the events only",
		)
	case slices.Contains(event.All(), event.Name(name)):
		return nil
	}

	names := make([]string, 0, len(event.All()))
	for _, known := range event.All() {
		names = append(names, string(known))
	}

	return derrors.Newf(
		derrors.CodeInvalidInput,
		"%q is not an event watch streams, which are %s",
		name,
		strings.Join(names, ", "),
	)
}

// snapshotLine is the status as of the newest event published.
func (c *Controller) snapshotLine() (ipc.WatchLine, error) {
	return c.snapshotAt(c.Events.Seq())
}

// snapshotAt is the current status as a snapshot covering events up to seq.
// An event published since may show in both.
func (c *Controller) snapshotAt(seq uint64) (ipc.WatchLine, error) {
	status, ok := c.infoHandler.statusData()
	if !ok {
		return ipc.WatchLine{}, derrors.New(derrors.CodeActionFailed, "config not available")
	}

	return ipc.WatchLine{Seq: seq, Event: watchSnapshot, Status: &status}, nil
}

// resync sends a snapshot in place of the events since the last line and
// returns its seq. replaced is the count already known replaced. The snapshot
// also replaces the queued events and the losses the bus has counted. Drain
// reads those and the seq under one bus lock hold.
func (c *Controller) resync(
	emit func(value any) error,
	sub *event.Subscription,
	replaced uint64,
) (uint64, error) {
	taken, seq := sub.Drain()

	line, err := c.snapshotAt(seq)
	if err != nil {
		return 0, err
	}

	line.Dropped = replaced + taken

	return line.Seq, emit(line)
}

// watchLineFor puts an event on the wire. Fields whose zero value means
// something (ok false, no sticky modifiers) are sent only for their events.
func watchLineFor(evt event.Event) ipc.WatchLine {
	line := ipc.WatchLine{
		Seq:      evt.Seq,
		Event:    string(evt.Name),
		Mode:     evt.Mode,
		Reason:   string(evt.Reason),
		Action:   evt.Action,
		BundleID: evt.BundleID,
		Slot:     evt.Slot,
		Monitor:  evt.Monitor,
	}

	if evt.Name == event.ConfigReload {
		line.OK = &evt.OK
	}

	if evt.Name == event.ScrollInvert || evt.Name == event.ScreenShareHide {
		line.On = &evt.On
	}

	if evt.Name == event.CursorSave || evt.Name == event.Select {
		line.X, line.Y = &evt.Point.X, &evt.Point.Y
	}

	if evt.Name == event.StickyModifiers {
		line.Modifiers = &evt.Modifiers
	}

	return line
}
