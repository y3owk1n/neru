//go:build !race

package app_test

// simRaceDetectorEnabled reports whether this test binary was built with
// -race. See simulation_wait_race_test.go.
const simRaceDetectorEnabled = false
