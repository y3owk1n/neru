//go:build race

package app_test

// simRaceDetectorEnabled is true when the test binary was built with -race.
// Go has no runtime query for it, and timing can't tell.
const simRaceDetectorEnabled = true
