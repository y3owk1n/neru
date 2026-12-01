//go:build !darwin && !linux && !windows

package appwatcher

import "go.uber.org/zap"

func platformRegisterWatcher(_ *Watcher) {}
func platformStartWatcher()              {}
func platformStopWatcher()               {}
func platformSetMCDetection(_ bool)      {}

// No UI-change source exists here, so watching is an accepted no-op.
func platformWatchFocusedAppUI(_ *zap.Logger) {}
func platformStopWatchingUI()                 {}
