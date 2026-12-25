//go:build integration && darwin

package accessibility_test

import (
	"context"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility"
	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility/native"
	nativedarwin "github.com/y3owk1n/neru/v2/internal/adapter/accessibility/native/darwin"
	"github.com/y3owk1n/neru/v2/internal/adapter/logger"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// leakWalkCount is how many full scans the leak test runs. A leak grows with
// each walk, so a handful of walks separates it from noise.
const leakWalkCount = 5

// TestTreeWalk_NoLeak requires every Element a walk makes to get
// exactly one Release, abandoned ones included, so the live wrapper count
// returns to baseline (#1150, #1152). Needs Accessibility permission and a
// focused app. Skipped in short mode.
func TestTreeWalk_NoLeak(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping input/permission-dependent integration test in short mode")
	}

	if !nativedarwin.CheckAccessibilityPermissions() {
		t.Skip("Accessibility permission not granted; cannot walk a real tree")
	}

	log := logger.Get()
	client := native.New(log, nil)
	adapter := accessibility.NewAdapter(log, client, false)

	// One context per walk. A shared deadline would add up across healthy
	// scans and fail a later one.
	walkOnce := func(what string) error {
		ctx, cancel := context.WithTimeout(context.Background(), integrationScanBudget)
		defer cancel()

		var err error

		runWithinBudget(t, what, func() {
			_, err = adapter.ClickableElements(ctx, ports.DefaultElementFilter())
		})

		return err
	}

	// Warm up first, since lazy singletons (system wide element, cached app
	// handles) outlive the first walk. runWithinBudget in walkOnce catches a
	// hang.
	warmupErr := walkOnce("warmup ClickableElements walk")
	if warmupErr != nil {
		t.Skipf("warmup walk failed (no scannable frontmost app?): %v", warmupErr)
	}

	baseline := nativedarwin.LiveElementCount()

	for walk := range leakWalkCount {
		// Results are domain elements, so the walk must already have released
		// every wrapper.
		walkErr := walkOnce("measured ClickableElements walk")
		if walkErr != nil {
			t.Fatalf("walk %d: ClickableElements() error = %v", walk, walkErr)
		}

		if live := nativedarwin.LiveElementCount(); live != baseline {
			t.Fatalf(
				"walk %d leaked AX element wrappers: live count %d, baseline %d — "+
					"some traversal constructed Elements it never released "+
					"(see the ownership rule in internal/adapter/platform/darwin/accessibility.h)",
				walk, live, baseline,
			)
		}
	}
}

func TestPrimeApplication_NoLeak(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping input/permission-dependent integration test in short mode")
	}

	if !nativedarwin.CheckAccessibilityPermissions() {
		t.Skip("Accessibility permission not granted; cannot walk a real tree")
	}

	log := logger.Get()
	adapter := accessibility.NewAdapter(log, native.New(log, nil), false)

	ctx, cancel := context.WithTimeout(context.Background(), integrationScanBudget)
	defer cancel()

	bundleID, err := adapter.FocusedAppBundleID(ctx)
	if err != nil || bundleID == "" {
		t.Skipf("no focused application to prime: %v", err)
	}

	baseline := nativedarwin.LiveElementCount()

	runWithinBudget(t, "PrimeApplication", func() {
		_, err = adapter.PrimeApplication(ctx, bundleID)
	})

	if err != nil {
		t.Fatalf("PrimeApplication() error = %v", err)
	}

	if live := nativedarwin.LiveElementCount(); live != baseline {
		t.Fatalf("priming leaked AX element wrappers: live count %d, baseline %d", live, baseline)
	}
}
