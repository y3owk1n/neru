//go:build linux

package inject

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

// Scrolls sent while a long one goes out run after it, in order. A scroll
// joins the one waiting before it only when it goes the same way with the
// same modifiers.
func TestPacedScroller_Order(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})

	var (
		ranMu sync.Mutex
		ran   []pacedScroll
	)

	first := true
	scroller := &pacedScroller{run: func(scroll pacedScroll) {
		if first {
			first = false

			<-release
		}

		ranMu.Lock()
		defer ranMu.Unlock()

		ran = append(ran, scroll)
	}}

	goBottom := pacedScroll{deltaY: -1_000_000}
	scrollUp := pacedScroll{deltaY: 50}
	goTop := pacedScroll{deltaY: 1_000_000}
	shiftUp := pacedScroll{deltaY: 50, modifiers: action.ModShift}
	scrollDown := pacedScroll{deltaY: -50}

	scroller.add(goBottom)
	scroller.add(scrollUp)
	scroller.add(goTop)
	scroller.add(shiftUp)
	scroller.add(scrollDown)
	scroller.add(scrollDown)

	if !scroller.busy() {
		t.Fatal("busy() = false with scrolls waiting, want true")
	}

	close(release)

	deadline := time.Now().Add(2 * time.Second)
	for scroller.busy() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}

	want := []pacedScroll{
		goBottom,
		{deltaY: 1_000_050}, // scroll_up and go_top go the same way
		shiftUp,
		{deltaY: -100},
	}

	ranMu.Lock()
	defer ranMu.Unlock()

	if !slices.Equal(ran, want) {
		t.Errorf("ran %v, want %v", ran, want)
	}
}
