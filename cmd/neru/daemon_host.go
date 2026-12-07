package main

import "github.com/y3owk1n/neru/internal/app"

// daemonHost runs the process lifecycle for one platform.
type daemonHost interface {
	Run(application *app.App) error
}
