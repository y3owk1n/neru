//go:build integration && linux && cgo

package linux

// A keyboard destroyed with a key down, against a real kernel. The kernel queues
// a release for each held key at unregister, but a read after the device is gone
// fails before returning it. A reader frozen across the removal reads only after
// the wake, so the capture sends the release itself. The test reads only its own
// uinput keyboard, so it's safe on a desktop.

import (
	"os"
	"testing"
	"time"

	"go.uber.org/zap"
)

func TestWaylandEvdevCapture_KeyboardGone(t *testing.T) {
	keyboard, err := createTestProxyKeyboard()
	if err != nil {
		t.Skipf("/dev/uinput is not writable here, so no keyboard can be created: %v", err)
	}

	var node *proxyNode

	deadline := time.Now().Add(proxyNodeAppearance)
	for node == nil && time.Now().Before(deadline) {
		node = keyboard.node()
		if node == nil {
			time.Sleep(waylandEvdevIdlePollInterval)
		}
	}

	if node == nil {
		keyboard.destroy()
		t.Fatal("the keyboard's event node did not appear")
	}

	capture := &waylandEvdevCapture{
		logger: zap.NewNop(),
		// Unbuffered, so the reader blocks on each event until the test takes it and
		// isn't reading when the keyboard goes away.
		events: make(chan waylandEvdevEvent),
		stopCh: make(chan struct{}),
		// Mark it as released on purpose so its reader doesn't rescan /dev/input on
		// exit.
		devices: map[*os.File]trackedDevice{node.file: {released: true}},
		files:   []*os.File{node.file},
	}

	// Grab it as the proxy does, so the press and the release queued at unregister
	// go only to this fd and never to the desktop session.
	grabErr := grabFile(node.file, true)
	if grabErr != nil {
		keyboard.destroy()
		t.Fatalf("grabbing the test keyboard: %v", grabErr)
	}

	capture.startReader(node.file)
	keyboard.key(evdevKeyLeftMeta, evdevValuePress)

	// Take the press, then the reader blocks handing over the queued sync report.
	// Like a reader frozen by a suspend, it isn't reading at the removal.
	select {
	case event := <-capture.events:
		if event.eventType != evdevEventKey || event.code != evdevKeyLeftMeta ||
			event.value != evdevValuePress {
			keyboard.destroy()
			t.Fatalf("first event from the keyboard = %+v, want a Super press", event)
		}
	case <-time.After(proxyNodeAppearance):
		keyboard.destroy()
		t.Fatal("the reader did not read the Super press")
	}

	keyboard.destroy()

	received := make(chan []waylandEvdevEvent)

	go func() {
		var events []waylandEvdevEvent
		for event := range capture.events {
			events = append(events, event)
		}

		received <- events
	}()

	exited := make(chan struct{})

	go func() {
		capture.done.Wait()
		close(exited)
	}()

	select {
	case <-exited:
	case <-time.After(proxyNodeAppearance):
		t.Fatal("the reader did not exit after its keyboard was destroyed")
	}

	close(capture.events)

	releases := 0

	for _, event := range <-received {
		if event.eventType == evdevEventKey && event.code == evdevKeyLeftMeta &&
			event.value == evdevValueRelease {
			releases++
		}
	}

	if releases != 1 {
		t.Errorf("Super released %d times after its keyboard was destroyed, want 1", releases)
	}
}
