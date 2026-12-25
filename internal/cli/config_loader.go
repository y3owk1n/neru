package cli

import (
	"github.com/y3owk1n/neru/v2/internal/adapter/platform"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/config/loader"
)

// clientConfigLoader builds the config loader for client-side commands
// (`config validate`, `doctor`, `roles explain`): defaults, no daemon, logger
// or alert. It wires the X11 inert words like the daemon, so they warn alike.
func clientConfigLoader() *loader.Service {
	svc := loader.NewService(config.DefaultConfig(), "", nil, nil)

	if platform.CurrentProfile().DisplayServer == platform.DisplayServerX11 {
		svc = svc.WithBackendInert(config.X11InertWords)
	}

	return svc
}
