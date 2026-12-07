//go:build integration && windows

package cli

import (
	"os"
	"testing"
)

// TestMain exits at once when this test binary runs with `launch`.
// TestServiceTask_RoundTrip registers a task that runs it that way. Without the
// exit, the task would rerun the tests and leave tasks and processes behind.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "launch" {
		os.Exit(0)
	}

	os.Exit(m.Run())
}
