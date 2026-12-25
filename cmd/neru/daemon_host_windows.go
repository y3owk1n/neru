//go:build windows

package main

import (
	"github.com/y3owk1n/neru/v2/internal/adapter/systray"
	"github.com/y3owk1n/neru/v2/internal/app"
)

type windowsDaemonHost struct{}

func newDaemonHost() daemonHost {
	return windowsDaemonHost{}
}

func (windowsDaemonHost) Run(application *app.App) error {
	// Backstop in case systray OnExit never fires. Cleanup is idempotent.
	defer application.Cleanup()

	runDone := make(chan error, 1)

	go func() {
		err := application.Run()
		if err != nil {
			systray.Quit()
		}

		runDone <- err
	}()

	systrayComponent := application.GetSystrayComponent()
	if systrayComponent != nil {
		systray.Run(systrayComponent.OnReady, systrayComponent.OnExit)
	} else {
		systray.RunHeadless(func() {}, func() {})
	}

	// Unblock waitForShutdown. Stop is idempotent.
	application.Stop()

	return <-runDone
}
