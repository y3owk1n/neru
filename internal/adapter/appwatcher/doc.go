// Package appwatcher reports app launch, exit, activation and screen changes to
// registered callbacks, plus front app switches, menu tracking and UI changes
// while watching the UI. Each platform's source is in platform_<os>.go, with
// platform_other.go as the fallback.
package appwatcher
