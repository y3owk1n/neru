//go:build linux

package main

import (
	"go.uber.org/zap"

	eventtaplinux "github.com/y3owk1n/neru/v2/internal/adapter/eventtap/linux"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/linux"
	"github.com/y3owk1n/neru/v2/internal/adapter/systray"
	"github.com/y3owk1n/neru/v2/internal/app"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

type linuxDaemonHost struct{}

func newDaemonHost() daemonHost {
	return linuxDaemonHost{}
}

func (linuxDaemonHost) Run(application *app.App) error {
	// Backstop in case systray OnExit never fires. Cleanup is idempotent.
	defer application.Cleanup()

	// Grab the keyboards now while no key is held, so the first mode hotkey
	// doesn't have to. Without cgo or /dev/input and /dev/uinput access, the
	// first mode reports its fallback.
	if platform.DetectLinuxBackend().IsWayland() {
		logger := application.Logger()

		go func() {
			err := eventtaplinux.WarmEvdevProxy(logger)
			if err != nil && !derrors.IsNotSupported(err) {
				logger.Warn(
					"Wayland keyboard proxy unavailable at launch; modes will use the overlay's keyboard focus",
					zap.Error(err),
				)
			}
		}()

		// Create the scroll wheel now so its startup delay happens at launch.
		// A failure is reported by the first scroll. Only Hyprland uses the wheel.
		if platform.IsHyprlandSession() {
			go func() {
				err := eventtaplinux.WarmScrollDevice()
				if err != nil {
					logger.Debug("Scroll wheel not created at launch", zap.Error(err))
				}
			}()
		}
	}

	// On KDE, libei input needs a one-time RemoteDesktop consent prompt. Show it
	// now so it doesn't hold the first action past the IPC timeout. No-op on
	// wlroots and X11.
	go func() {
		err := linux.WarmWaylandInput()
		if err != nil {
			// No consent in time, or no portal. The first action connects lazily
			// and can exceed the IPC timeout.
			application.Logger().Warn(
				"Wayland input warm-up failed; first action may be slow until the RemoteDesktop consent prompt is approved",
				zap.Error(err),
			)

			return
		}

		if !linux.HasKeyboard() {
			if linux.UinputKeyboardAvailable() {
				application.Logger().Warn(
					"Wayland input warm-up complete but RemoteDesktop portal did not grant a " +
						"keyboard device; sticky modifiers will be unavailable, and \"action feed\" " +
						"still types through uinput. Restart neru and check \"Enable keyboard\" in " +
						"the consent prompt; if the prompt does not appear, run `flatpak " +
						"permission-remove kde-authorized remote-desktop \"\"` first to clear the saved grant",
				)

				return
			}

			application.Logger().Warn(
				"Wayland input warm-up complete but RemoteDesktop portal did not grant a " +
					"keyboard device; \"action feed\" and sticky modifiers will be unavailable. " +
					"Restart neru and check \"Enable keyboard\" in the consent prompt; if the " +
					"prompt does not appear, run `flatpak permission-remove kde-authorized " +
					"remote-desktop \"\"` first to clear the saved grant",
			)

			return
		}

		application.Logger().Info("Wayland input warm-up complete")
	}()

	runDone := make(chan error, 1)

	go func() {
		err := application.Run()
		if err != nil {
			systray.Quit()
		}

		runDone <- err
	}()

	// The systray loop is the main loop, over D-Bus SNI or headless. It blocks
	// until systray.Quit() (Quit menu item, app.Run error, or signal).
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
