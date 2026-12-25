//go:build integration && linux && cgo

package inject

import (
	"image"
	"math"
	"os"
	"testing"
	"time"

	linuxplatform "github.com/y3owk1n/neru/v2/internal/adapter/platform/linux"
	"github.com/y3owk1n/neru/v2/internal/domain/motion"
)

// probeNotchPixels is one wheel notch, hardcoded so the test doesn't inherit
// the conversion it checks. TestScrollNotches_Rounding fails if
// the package constant drifts.
const probeNotchPixels = 30

// axisSourceContinuous is wl_pointer.axis_source's `continuous` member,
// hardcoded for the same reason.
const axisSourceContinuous = 2

// useSmoothScroll sets the smooth scroll settings for the rest of the test.
func useSmoothScroll(t *testing.T, scroll motion.SmoothScroll) {
	t.Helper()

	linuxplatform.SetAnimationSource(func() (motion.Animation, bool) {
		return motion.Animation{Scroll: scroll}, true
	})
	t.Cleanup(func() { linuxplatform.SetAnimationSource(nil) })
}

// requireDesktop skips unless the run opted into driving the real desktop.
// `just test-desktop` and the headless sway CI leg set it. Plain `just test`
// doesn't.
func requireDesktop(t *testing.T) {
	t.Helper()

	if os.Getenv("NERU_DESKTOP_TESTS") == "" {
		t.Skip("skipping desktop-driving test; run `just test-desktop` to include it")
	}

	if os.Getenv("WAYLAND_DISPLAY") == "" {
		t.Skip("skipping: no Wayland session; this measures the wlroots injection path")
	}
}

// startProbe maps the probe window for one test.
func startProbe(t *testing.T) *scrollProbe {
	t.Helper()

	probe, ok := startScrollProbe()
	if !ok {
		t.Skip("skipping: could not map a Wayland window in this session")
	}

	t.Cleanup(probe.stop)

	return probe
}

// pump dispatches for d, reading compositor events as they arrive during the
// animation.
func pump(probe *scrollProbe, d time.Duration) {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		probe.dispatch(20)
	}
}

// aimAtTheProbe moves the pointer over the probe window and waits for pointer
// focus. A client without it receives no scroll.
func aimAtTheProbe(t *testing.T, probe *scrollProbe) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)

	for time.Now().Before(deadline) {
		_ = MoveMouseToPoint(image.Point{X: 400, Y: 400})

		pump(probe, 100*time.Millisecond)

		if probe.entered() {
			return
		}
	}

	t.Fatal("the pointer never entered the probe window; nothing could be measured")
}

// TestScrollAtCursor_SmoothSubNotch needs Wayland. X11
// scrolls in whole notches only.
func TestScrollAtCursor_SmoothSubNotch(t *testing.T) {
	requireDesktop(t)

	probe := startProbe(t)
	aimAtTheProbe(t, probe)

	useSmoothScroll(t, motion.SmoothScroll{
		Enabled:          true,
		Steps:            16,
		MaxDuration:      200,
		DurationPerPixel: 1.0,
	})

	// One notch over sixteen steps. A backend limited to notches would deliver one
	// event or none.
	err := ScrollAtCursor(0, -probeNotchPixels, 0)
	if err != nil {
		t.Fatalf("ScrollAtCursor with smooth scroll on failed: %v", err)
	}

	pump(probe, 3*time.Second)

	delivered := probe.axisEvents()
	if len(delivered) < 2 {
		t.Fatalf("the probe received %d scroll events; an animated scroll arrives as several",
			len(delivered))
	}

	var (
		subNotch int
		total    float64
	)

	for _, event := range delivered {
		total += math.Abs(event.value)

		if event.hasStep {
			t.Errorf("a delivered event carried a wheel-step count (%v); "+
				"an animated step is a distance, not a notch", event.value)
		}

		// A wheel source invites the app to round the fraction back to a
		// detent.
		if event.source != axisSourceContinuous {
			t.Errorf("a delivered event declared axis source %d, want %d (continuous)",
				event.source, axisSourceContinuous)
		}

		if event.value != 0 && math.Abs(event.value) < probeNotchPixels {
			subNotch++
		}
	}

	if subNotch == 0 {
		t.Fatalf("every delivered event was a whole notch or more (%d events, %v total); "+
			"the sub-notch deltas did not survive the compositor", len(delivered), total)
	}
}

// TestScrollAtCursor_WholeNotches is the control for
// the test above.
func TestScrollAtCursor_WholeNotches(t *testing.T) {
	requireDesktop(t)

	probe := startProbe(t)
	aimAtTheProbe(t, probe)

	useSmoothScroll(t, motion.SmoothScroll{})

	err := ScrollAtCursor(0, -probeNotchPixels, 0)
	if err != nil {
		t.Fatalf("ScrollAtCursor with smooth scroll off failed: %v", err)
	}

	pump(probe, 2*time.Second)

	delivered := probe.axisEvents()
	if len(delivered) == 0 {
		t.Fatal("the probe received no scroll at all; the session cannot inject")
	}

	for _, event := range delivered {
		if math.Abs(event.value) < probeNotchPixels {
			t.Errorf("an unanimated scroll delivered %v, less than one notch", event.value)
		}
	}
}

// TestScrollAtCursor_PositiveDeltaX expects the opposite sign at
// the app. Wayland reads a positive axis as right.
func TestScrollAtCursor_PositiveDeltaX(t *testing.T) {
	requireDesktop(t)

	tests := []struct {
		name   string
		deltaX int
		want   string
	}{
		{name: "positive deltaX scrolls left", deltaX: probeNotchPixels, want: "left"},
		{name: "negative deltaX scrolls right", deltaX: -probeNotchPixels, want: "right"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			probe := startProbe(t)
			aimAtTheProbe(t, probe)

			useSmoothScroll(t, motion.SmoothScroll{})

			err := ScrollAtCursor(testCase.deltaX, 0, 0)
			if err != nil {
				t.Fatalf("ScrollAtCursor(%d, 0) failed: %v", testCase.deltaX, err)
			}

			pump(probe, 2*time.Second)

			var total float64
			for _, event := range probe.axisEvents() {
				total += event.horizontal
			}

			if total == 0 {
				t.Fatal("the probe received no horizontal scroll at all")
			}

			got := "left"
			if total > 0 {
				got = "right"
			}

			if got != testCase.want {
				t.Errorf("ScrollAtCursor(%d, 0) scrolled %s by %v, want %s",
					testCase.deltaX, got, math.Abs(total), testCase.want)
			}
		})
	}
}
